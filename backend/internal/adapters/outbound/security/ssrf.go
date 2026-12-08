package security

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"syscall"
	"time"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
)

// ErrSSRFBlocked indica que el destino de una petición saliente no está
// permitido (OWASP API7 / A10, MITRE T1190).
var ErrSSRFBlocked = errors.New("security: destination address is not allowed")

// NetPolicy decide qué direcciones IP puede contactar un cliente saliente.
type NetPolicy struct {
	BlockLocalhost     bool // loopback y dirección no especificada
	BlockLocalNets     bool // RFC 1918, RFC 4193 (ULA) y CGNAT
	BlockBogonNets     bool // link-local, documentación, multicast, reservadas
	BlockCloudMetadata bool // 169.254.169.254, fd00:ec2::254, ...
	// AllowNets tiene prioridad sobre las demás reglas salvo los metadatos
	// cloud, que no pueden permitirse si BlockCloudMetadata está activo.
	AllowNets []netip.Prefix
	BlockNets []netip.Prefix
	// DNS64Nets son prefijos NAT64 (RFC 6052); la IPv4 embebida se evalúa
	// también, para que 64:ff9b::a9fe:a9fe no esquive el bloqueo de
	// 169.254.169.254.
	DNS64Nets []netip.Prefix
}

// DefaultDNS64Nets son el prefijo bien conocido y el de uso local.
var DefaultDNS64Nets = []netip.Prefix{
	netip.MustParsePrefix("64:ff9b::/96"),
	netip.MustParsePrefix("64:ff9b:1::/48"),
}

// PublicOnlyPolicy bloquea toda dirección no pública: la usan la descarga de
// fotos de IA, Iconify y cualquier URL sugerida por un tercero.
func PublicOnlyPolicy() NetPolicy {
	return NetPolicy{
		BlockLocalhost: true, BlockLocalNets: true, BlockBogonNets: true, BlockCloudMetadata: true,
		DNS64Nets: DefaultDNS64Nets,
	}
}

// ParsePrefixes convierte CIDR de configuración en prefijos.
func ParsePrefixes(cidrs []string) ([]netip.Prefix, error) {
	out := make([]netip.Prefix, 0, len(cidrs))
	for _, c := range cidrs {
		c = strings.TrimSpace(c)
		if c == "" {
			continue
		}
		p, err := netip.ParsePrefix(c)
		if err != nil {
			return nil, fmt.Errorf("security: invalid CIDR %q: %w", c, err)
		}
		out = append(out, p.Masked())
	}
	return out, nil
}

var (
	cloudMetadata = prefixes(
		"169.254.169.254/32", // AWS, GCP, Azure, OpenStack, DigitalOcean
		"169.254.170.2/32",   // AWS ECS task metadata
		"100.100.100.200/32", // Alibaba Cloud
		"192.0.0.192/32",     // Oracle Cloud
		"fd00:ec2::254/128",  // AWS IMDS IPv6
	)
	localNets = prefixes(
		"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", // RFC 1918
		"100.64.0.0/10", // CGNAT (RFC 6598)
		"fc00::/7",      // ULA (RFC 4193)
	)
	bogonNets = prefixes(
		"0.0.0.0/8", "169.254.0.0/16", "192.0.0.0/24", "192.0.2.0/24",
		"198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24",
		"224.0.0.0/4", "240.0.0.0/4",
		"100::/64", "2001:db8::/32", "fe80::/10", "fec0::/10", "ff00::/8",
	)
	sixToFour = netip.MustParsePrefix("2002::/16")
)

func prefixes(cidrs ...string) []netip.Prefix {
	out := make([]netip.Prefix, len(cidrs))
	for i, c := range cidrs {
		out[i] = netip.MustParsePrefix(c)
	}
	return out
}

func inAny(ip netip.Addr, ps []netip.Prefix) bool {
	for _, p := range ps {
		if p.Contains(ip) {
			return true
		}
	}
	return false
}

// Check devuelve ErrSSRFBlocked (envuelto con el motivo) si ip no está
// permitida por la política.
func (p NetPolicy) Check(ip netip.Addr) error {
	if !ip.IsValid() {
		return fmt.Errorf("%w: invalid address", ErrSSRFBlocked)
	}
	ip = ip.Unmap().WithZone("")
	candidates := []netip.Addr{ip}
	if v4, ok := embeddedIPv4(ip, p.DNS64Nets); ok {
		candidates = append(candidates, v4)
	}
	for _, c := range candidates {
		if err := p.checkOne(c); err != nil {
			return err
		}
	}
	return nil
}

func (p NetPolicy) checkOne(ip netip.Addr) error {
	if p.BlockCloudMetadata && inAny(ip, cloudMetadata) {
		return fmt.Errorf("%w: cloud metadata endpoint", ErrSSRFBlocked)
	}
	if inAny(ip, p.AllowNets) {
		return nil
	}
	switch {
	case inAny(ip, p.BlockNets):
		return fmt.Errorf("%w: blocked network", ErrSSRFBlocked)
	case p.BlockLocalhost && (ip.IsLoopback() || ip.IsUnspecified()):
		return fmt.Errorf("%w: loopback", ErrSSRFBlocked)
	case p.BlockLocalNets && inAny(ip, localNets):
		return fmt.Errorf("%w: private network", ErrSSRFBlocked)
	case p.BlockBogonNets && (inAny(ip, bogonNets) || ip.IsMulticast() || ip.IsLinkLocalUnicast()):
		return fmt.Errorf("%w: bogon network", ErrSSRFBlocked)
	}
	return nil
}

// embeddedIPv4 extrae la IPv4 de una dirección NAT64 (RFC 6052, longitudes
// 32, 40, 48, 56, 64 y 96) o 6to4 (2002::/16).
func embeddedIPv4(ip netip.Addr, dns64 []netip.Prefix) (netip.Addr, bool) {
	if !ip.Is6() {
		return netip.Addr{}, false
	}
	b := ip.As16()
	if sixToFour.Contains(ip) {
		return netip.AddrFrom4([4]byte{b[2], b[3], b[4], b[5]}), true
	}
	for _, p := range dns64 {
		if !p.Contains(ip) {
			continue
		}
		// Posiciones de los 4 octetos IPv4; el octeto 8 (bits 64..71) es "u"
		// y se salta (RFC 6052 §2.2).
		var idx [4]int
		switch p.Bits() {
		case 32:
			idx = [4]int{4, 5, 6, 7}
		case 40:
			idx = [4]int{5, 6, 7, 9}
		case 48:
			idx = [4]int{6, 7, 9, 10}
		case 56:
			idx = [4]int{7, 9, 10, 11}
		case 64:
			idx = [4]int{9, 10, 11, 12}
		case 96:
			idx = [4]int{12, 13, 14, 15}
		default:
			continue
		}
		return netip.AddrFrom4([4]byte{b[idx[0]], b[idx[1]], b[idx[2]], b[idx[3]]}), true
	}
	return netip.Addr{}, false
}

// Resolver resuelve nombres; se inyecta en tests.
type Resolver interface {
	LookupNetIP(ctx context.Context, network, host string) ([]netip.Addr, error)
}

// Guard aplica una NetPolicy a conexiones salientes y registra cada bloqueo
// como evento de auditoría "ssrf.blocked".
type Guard struct {
	policy   NetPolicy
	audit    out.SecurityAuditLogger
	resolver Resolver
	// Component identifica al cliente en la auditoría (notifier, ai, iconify).
	component string
}

// NewGuard crea una guardia. audit puede ser nil.
func NewGuard(component string, policy NetPolicy, audit out.SecurityAuditLogger) *Guard {
	return &Guard{policy: policy, audit: audit, resolver: net.DefaultResolver, component: component}
}

// WithResolver sustituye el resolvedor DNS (tests).
func (g *Guard) WithResolver(r Resolver) *Guard { g.resolver = r; return g }

func (g *Guard) blocked(ctx context.Context, host string, err error) error {
	if g.audit != nil {
		g.audit.Record(ctx, out.AuditRecord{
			Event: out.AuditSSRFBlocked, Outcome: out.OutcomeDenied, At: time.Now().UTC(),
			Detail: map[string]string{"component": g.component, "host": host, "reason": err.Error()},
		})
	}
	return err
}

// Dialer devuelve el publicOnlyDialer: comprueba la IP ya resuelta justo
// antes de conectar (Control), por lo que un rebinding DNS entre la
// comprobación y la conexión no lo esquiva.
func (g *Guard) Dialer(timeout time.Duration) *net.Dialer {
	return &net.Dialer{
		Timeout: timeout,
		Control: func(network, address string, _ syscall.RawConn) error {
			ap, err := netip.ParseAddrPort(address)
			if err != nil {
				return g.blocked(context.Background(), address, fmt.Errorf("%w: unparsable address", ErrSSRFBlocked))
			}
			if err := g.policy.Check(ap.Addr()); err != nil {
				return g.blocked(context.Background(), ap.Addr().String(), err)
			}
			return nil
		},
	}
}

// CheckURL valida una URL antes de usarla: esquema http(s), sin
// credenciales embebidas y con todas sus IPs resueltas permitidas.
func (g *Guard) CheckURL(ctx context.Context, raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return g.blocked(ctx, "", fmt.Errorf("%w: invalid or non-network URL", ErrSSRFBlocked))
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return g.blocked(ctx, u.Hostname(), fmt.Errorf("%w: scheme %q", ErrSSRFBlocked, u.Scheme))
	}
	if u.User != nil {
		return g.blocked(ctx, u.Hostname(), fmt.Errorf("%w: credentials in URL", ErrSSRFBlocked))
	}
	return g.CheckHost(ctx, u.Hostname())
}

// CheckHost resuelve host y comprueba todas sus direcciones.
func (g *Guard) CheckHost(ctx context.Context, host string) error {
	if ip, err := netip.ParseAddr(host); err == nil {
		if err := g.policy.Check(ip); err != nil {
			return g.blocked(ctx, host, err)
		}
		return nil
	}
	addrs, err := g.resolver.LookupNetIP(ctx, "ip", host)
	if err != nil || len(addrs) == 0 {
		return fmt.Errorf("security: resolve %q: %w", host, err)
	}
	for _, a := range addrs {
		if err := g.policy.Check(a); err != nil {
			return g.blocked(ctx, host, err)
		}
	}
	return nil
}

// maxRedirects acota las redirecciones de un cliente guardado.
const maxRedirects = 5

// CheckRedirect es la RedirectGuard: limita redirecciones, prohíbe esquemas
// distintos de http(s) y valida el nuevo destino antes de seguirlo.
func (g *Guard) CheckRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= maxRedirects {
		return fmt.Errorf("security: stopped after %d redirects", maxRedirects)
	}
	return g.CheckURL(req.Context(), req.URL.String())
}

// HTTPClient devuelve un cliente con el publicOnlyDialer, la RedirectGuard,
// sin proxy de entorno (un proxy evitaría la comprobación de IP) y timeout.
// Si timeout supera la espera de cabeceras por defecto (30 s), esta se amplía
// hasta timeout: un modelo con búsqueda web (Gemini + google_search) puede
// tardar más de 30 s en empezar a responder.
func (g *Guard) HTTPClient(timeout time.Duration) *http.Client {
	c := &http.Client{Timeout: timeout}
	g.Install(c)
	if t, ok := c.Transport.(*http.Transport); ok && timeout > t.ResponseHeaderTimeout {
		t.ResponseHeaderTimeout = timeout
	}
	return c
}

// Install aplica la guardia a un cliente existente (InstallNotifierRedirectGuard).
func (g *Guard) Install(c *http.Client) {
	d := g.Dialer(10 * time.Second)
	c.Transport = &http.Transport{
		Proxy:                 nil,
		DialContext:           d.DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          10,
		IdleConnTimeout:       30 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
	}
	c.CheckRedirect = g.CheckRedirect
}
