package security

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
)

type recordingAudit struct {
	mu      sync.Mutex
	records []out.AuditRecord
}

func (r *recordingAudit) Record(_ context.Context, rec out.AuditRecord) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.records = append(r.records, rec)
}

func (r *recordingAudit) count(e out.AuditEvent) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for _, rec := range r.records {
		if rec.Event == e {
			n++
		}
	}
	return n
}

type fakeResolver map[string][]netip.Addr

func (f fakeResolver) LookupNetIP(_ context.Context, _, host string) ([]netip.Addr, error) {
	if a, ok := f[host]; ok {
		return a, nil
	}
	return nil, errors.New("no such host")
}

func TestPublicOnlyPolicyBlocksNonPublicAddresses(t *testing.T) {
	p := PublicOnlyPolicy()
	blocked := []string{
		"169.254.169.254",          // metadatos cloud (gate Fase 3)
		"64:ff9b::a9fe:a9fe",       // 169.254.169.254 vía NAT64 /96 (gate Fase 3)
		"64:ff9b::7f00:1",          // 127.0.0.1 vía NAT64
		"64:ff9b:1:a9fe:a9:fe00::", // 169.254.169.254 vía prefijo local /48 (RFC 6052)
		"2002:a9fe:a9fe::1",        // 6to4 con IPv4 de metadatos
		"::ffff:169.254.169.254",   // IPv4 mapeada
		"fd00:ec2::254",            // IMDS IPv6
		"100.100.100.200",          // Alibaba
		"127.0.0.1", "::1", "0.0.0.0", "::",
		"10.1.2.3", "172.16.0.1", "192.168.1.1", "100.64.0.1", "fd12:3456::1",
		"169.254.1.1", "fe80::1", "224.0.0.1", "ff02::1", "240.0.0.1", "192.0.2.1", "2001:db8::1",
	}
	for _, s := range blocked {
		err := p.Check(netip.MustParseAddr(s))
		if !errors.Is(err, ErrSSRFBlocked) {
			t.Errorf("%s should be blocked, got %v", s, err)
		}
	}
	for _, s := range []string{"8.8.8.8", "1.1.1.1", "2606:4700:4700::1111", "64:ff9b::808:808"} {
		if err := p.Check(netip.MustParseAddr(s)); err != nil {
			t.Errorf("%s should be allowed: %v", s, err)
		}
	}
}

func TestNotifierPolicyDefaults(t *testing.T) {
	// Valores por defecto de BRAVOHOME_NOTIFIER_*: LAN permitida, loopback,
	// bogons y metadatos bloqueados.
	p := NetPolicy{BlockLocalhost: true, BlockBogonNets: true, BlockCloudMetadata: true, DNS64Nets: DefaultDNS64Nets}

	if err := p.Check(netip.MustParseAddr("192.168.1.20")); err != nil {
		t.Fatalf("LAN notifier should be allowed: %v", err)
	}
	for _, s := range []string{"127.0.0.1", "169.254.169.254", "64:ff9b::a9fe:a9fe"} {
		if err := p.Check(netip.MustParseAddr(s)); err == nil {
			t.Errorf("%s should be blocked", s)
		}
	}
}

func TestAllowAndBlockNets(t *testing.T) {
	allow, _ := ParsePrefixes([]string{"127.0.0.0/8", "169.254.169.254/32"})
	block, _ := ParsePrefixes([]string{"203.0.113.0/24", " 8.8.8.0/24 "})
	p := NetPolicy{BlockLocalhost: true, BlockCloudMetadata: true, AllowNets: allow, BlockNets: block}

	if err := p.Check(netip.MustParseAddr("127.0.0.1")); err != nil {
		t.Fatalf("allow list should win over loopback block: %v", err)
	}
	if err := p.Check(netip.MustParseAddr("169.254.169.254")); err == nil {
		t.Fatal("cloud metadata cannot be allow-listed")
	}
	if err := p.Check(netip.MustParseAddr("8.8.8.8")); err == nil {
		t.Fatal("block list should apply")
	}
	if _, err := ParsePrefixes([]string{"nope"}); err == nil {
		t.Fatal("expected CIDR error")
	}
}

func TestGuardCheckURL(t *testing.T) {
	audit := &recordingAudit{}
	g := NewGuard("ai", PublicOnlyPolicy(), audit).WithResolver(fakeResolver{
		"public.example":  {netip.MustParseAddr("93.184.216.34")},
		"rebind.example":  {netip.MustParseAddr("93.184.216.34"), netip.MustParseAddr("169.254.169.254")},
		"metadata.google": {netip.MustParseAddr("169.254.169.254")},
	})
	ctx := context.Background()

	if err := g.CheckURL(ctx, "https://public.example/img.jpg"); err != nil {
		t.Fatalf("public URL: %v", err)
	}
	for _, u := range []string{
		"http://169.254.169.254/latest/meta-data/",
		"http://[64:ff9b::a9fe:a9fe]/latest/meta-data/",
		"http://metadata.google/computeMetadata/v1/",
		"http://rebind.example/",
		"file:///etc/passwd",
		"gopher://public.example/",
		"https://user:pass@public.example/",
	} {
		if err := g.CheckURL(ctx, u); !errors.Is(err, ErrSSRFBlocked) {
			t.Errorf("%s should be blocked, got %v", u, err)
		}
	}
	if audit.count(out.AuditSSRFBlocked) != 7 {
		t.Fatalf("expected 7 ssrf.blocked audit events, got %d", audit.count(out.AuditSSRFBlocked))
	}
}

// El dialer bloquea en el momento de conectar, aunque la URL pase la
// validación previa (DNS rebinding) o sea una redirección.
func TestGuardedClientBlocksLoopbackAndRedirects(t *testing.T) {
	audit := &recordingAudit{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	client := NewGuard("test", PublicOnlyPolicy(), audit).HTTPClient(2 * time.Second)

	res, err := client.Get(srv.URL)
	if res != nil {
		_ = res.Body.Close()
	}

	if !errors.Is(err, ErrSSRFBlocked) {
		t.Fatalf("expected ssrf block when dialing loopback, got %v", err)
	}
	if audit.count(out.AuditSSRFBlocked) == 0 {
		t.Fatal("expected audit event")
	}
}

func TestRedirectGuard(t *testing.T) {
	g := NewGuard("test", PublicOnlyPolicy(), nil)
	req := httptest.NewRequest(http.MethodGet, "http://169.254.169.254/", nil)

	if err := g.CheckRedirect(req, []*http.Request{{}}); !errors.Is(err, ErrSSRFBlocked) {
		t.Fatalf("redirect to metadata should be blocked: %v", err)
	}
	pub := httptest.NewRequest(http.MethodGet, "http://8.8.8.8/", nil)
	if err := g.CheckRedirect(pub, make([]*http.Request, maxRedirects)); err == nil {
		t.Fatal("too many redirects should fail")
	}
	if err := g.CheckRedirect(pub, nil); err != nil {
		t.Fatalf("public redirect: %v", err)
	}
}

func FuzzPolicyCheckNeverPanics(f *testing.F) {
	for _, s := range []string{"169.254.169.254", "64:ff9b::a9fe:a9fe", "2002::1", "::"} {
		f.Add(s)
	}
	p := PublicOnlyPolicy()
	f.Fuzz(func(t *testing.T, s string) {
		ip, err := netip.ParseAddr(s)
		if err != nil {
			return
		}
		_ = p.Check(ip)
		if v4, ok := embeddedIPv4(ip, DefaultDNS64Nets); ok && p.Check(v4) != nil && p.Check(ip) == nil {
			t.Fatalf("%s embeds blocked %s but passed", ip, v4)
		}
	})
}

func TestHTTPClientExtendsResponseHeaderTimeout(t *testing.T) {
	g := NewGuard("test", PublicOnlyPolicy(), nil)
	short := g.HTTPClient(10 * time.Second).Transport.(*http.Transport)
	long := g.HTTPClient(180 * time.Second).Transport.(*http.Transport)
	if short.ResponseHeaderTimeout != 30*time.Second {
		t.Errorf("short client header timeout = %s, want 30s", short.ResponseHeaderTimeout)
	}
	if long.ResponseHeaderTimeout != 180*time.Second {
		t.Errorf("long client header timeout = %s, want 180s", long.ResponseHeaderTimeout)
	}
}
