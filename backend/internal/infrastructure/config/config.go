// Package config carga la configuración BRAVOHOME_* (ardanlabs/conf).
//
// Orden de precedencia, de menor a mayor:
//  1. valores por defecto de las etiquetas conf;
//  2. fichero .env (BRAVOHOME_ENV_FILE, por defecto ./.env), que nunca
//     sobrescribe variables ya definidas en el entorno;
//  3. variables de entorno;
//  4. ficheros de secretos BRAVOHOME_<NOMBRE>_FILE (Docker/K8s secrets), que
//     tienen precedencia sobre la variable plana.
//
// Los secretos usan el tipo Secret, que se redacta como "[REDACTED]" al
// serializar en JSON o imprimir (NIST CSF Protect, MITRE T1552).
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"

	"github.com/ardanlabs/conf/v3"
)

// Prefix es el prefijo de todas las variables de entorno.
const Prefix = "BRAVOHOME"

// MinAPIKeyPepperBytes es la longitud mínima del pepper de API keys.
const MinAPIKeyPepperBytes = 32

// Modos de ejecución.
const (
	ModeDevelopment = "development"
	ModeProduction  = "production"
)

// Redacted es el texto que sustituye a un secreto.
const Redacted = "[REDACTED]"

// Secret es una cadena sensible. Nunca se imprime ni se serializa en claro.
type Secret string

// Reveal devuelve el valor en claro; usarlo solo donde se consume el secreto.
func (s Secret) Reveal() string { return string(s) }

// IsSet indica si el secreto tiene valor.
func (s Secret) IsSet() bool { return s != "" }

// String redacta el secreto (fmt, logs).
func (s Secret) String() string {
	if s == "" {
		return ""
	}
	return Redacted
}

// GoString redacta el secreto en %#v.
func (s Secret) GoString() string { return s.String() }

// MarshalJSON redacta el secreto.
func (s Secret) MarshalJSON() ([]byte, error) { return json.Marshal(s.String()) }

// MarshalText redacta el secreto en codificadores de texto.
func (s Secret) MarshalText() ([]byte, error) { return []byte(s.String()), nil }

// Config es la configuración completa del backend (sección 7.1).
type Config struct {
	conf.Version
	Args conf.Args

	Mode         string `conf:"default:development"`
	Demo         bool   `conf:"default:false"`
	DemoPassword Secret `conf:"default:demodemo,mask"`
	Debug        Debug
	Log          Log
	Web          Web
	Database     Database
	Storage      Storage
	Auth         Auth
	Options      Options
	OIDC         OIDC
	AI           AI
	Search       Search
	LabelMaker   LabelMaker
	Thumbnail    Thumbnail
	Barcode      Barcode
	ImageSearch  ImageSearch
	Mailer       Mailer
	Notifier     Notifier
	Otel         Otel
}

// Debug controla pprof/expvar, que solo escuchan en 127.0.0.1.
type Debug struct {
	Enabled bool `conf:"default:false"`
	Port    int  `conf:"default:4000"`
}

// Log configura zerolog.
type Log struct {
	Level  string `conf:"default:info"`
	Format string `conf:"default:text"`
}

// Web configura el servidor HTTP.
type Web struct {
	Port           int `conf:"default:7745"`
	Host           string
	MaxUploadSize  int64         `conf:"default:10"`
	MaxImportSize  int64         `conf:"default:1024"`
	MaxParseMemory int64         `conf:"default:64"`
	ReadTimeout    time.Duration `conf:"default:10s"`
	WriteTimeout   time.Duration `conf:"default:10s"`
	IdleTimeout    time.Duration `conf:"default:30s"`
}

// MaxBodyBytes es el límite general del cuerpo: MaxUploadSize + 1 MB.
func (w Web) MaxBodyBytes() int64 { return (w.MaxUploadSize + 1) << 20 }

// MaxImportBodyBytes es el límite de POST /group/import: MaxImportSize + 1 MB.
func (w Web) MaxImportBodyBytes() int64 { return (w.MaxImportSize + 1) << 20 }

// Addr devuelve la dirección TCP de escucha.
func (w Web) Addr() string {
	if w.Host == "" || strings.Contains(w.Host, "://") {
		return fmt.Sprintf(":%d", w.Port)
	}
	return net.JoinHostPort(w.Host, fmt.Sprint(w.Port))
}

// Database configura SQLite3 o PostgreSQL.
type Database struct {
	Driver           string `conf:"default:sqlite3"`
	SqlitePath       string `conf:"default:./.data/bravohome.db?_pragma=busy_timeout=999&_pragma=journal_mode=WAL&_fk=1&_time_format=sqlite"`
	Host             string
	Port             int `conf:"default:5432"`
	Username         string
	Password         Secret `conf:"mask"`
	Database         string
	SslMode          string `conf:"default:require"`
	SslRootCert      string
	SslCert          string
	SslKey           string
	PubSubConnString string `conf:"default:mem://{{ .Topic }}"`
}

// DSN devuelve la cadena de conexión del driver configurado. Contiene la
// contraseña en claro: no registrarla nunca.
func (d Database) DSN() string {
	if d.Driver != "postgres" {
		return d.SqlitePath
	}
	u := url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(d.Username, d.Password.Reveal()),
		Host:   net.JoinHostPort(d.Host, fmt.Sprint(d.Port)),
		Path:   "/" + d.Database,
	}
	q := url.Values{}
	q.Set("sslmode", d.SslMode)
	if d.SslRootCert != "" {
		q.Set("sslrootcert", d.SslRootCert)
	}
	if d.SslCert != "" {
		q.Set("sslcert", d.SslCert)
	}
	if d.SslKey != "" {
		q.Set("sslkey", d.SslKey)
	}
	u.RawQuery = q.Encode()
	return u.String()
}

// Storage configura el almacenamiento de blobs (gocloud.dev).
type Storage struct {
	ConnString string `conf:"default:file:///./"`
	PrefixPath string `conf:"default:.data"`
}

// Auth configura credenciales y limitación de intentos.
type Auth struct {
	APIKeyPepper Secret `conf:"env:AUTH_API_KEY_PEPPER,mask"`
	RateLimit    RateLimit
}

// RateLimit configura authLimiter (5 fallos/min, backoff 10s..5m).
type RateLimit struct {
	Enabled     bool          `conf:"default:true"`
	Window      time.Duration `conf:"default:1m"`
	MaxAttempts int           `conf:"default:5"`
	BaseBackoff time.Duration `conf:"default:10s"`
	MaxBackoff  time.Duration `conf:"default:5m"`
}

// Options son opciones funcionales del servidor.
type Options struct {
	Hostname             string
	CurrencyConfig       string
	AllowRegistration    bool `conf:"default:true"`
	AutoIncrementAssetID bool `conf:"default:true,env:OPTIONS_AUTO_INCREMENT_ASSET_ID"`
	GithubReleaseCheck   bool `conf:"default:true"`
	AllowAnalytics       bool `conf:"default:false"`
	AllowLocalLogin      bool `conf:"default:true"`
	TrustProxy           bool `conf:"default:false"`
}

// OIDC configura el login con un proveedor OpenID Connect.
type OIDC struct {
	Enabled            bool          `conf:"default:false,env:OIDC_ENABLED"`
	IssuerURL          string        `conf:"env:OIDC_ISSUER_URL"`
	DiscoveryURL       string        `conf:"env:OIDC_DISCOVERY_URL"`
	ClientID           string        `conf:"env:OIDC_CLIENT_ID"`
	ClientSecret       Secret        `conf:"env:OIDC_CLIENT_SECRET,mask"`
	Scope              string        `conf:"default:openid profile email,env:OIDC_SCOPE"`
	AllowedGroups      []string      `conf:"env:OIDC_ALLOWED_GROUPS"`
	GroupClaim         string        `conf:"default:groups,env:OIDC_GROUP_CLAIM"`
	EmailClaim         string        `conf:"default:email,env:OIDC_EMAIL_CLAIM"`
	NameClaim          string        `conf:"default:name,env:OIDC_NAME_CLAIM"`
	EmailVerifiedClaim string        `conf:"default:email_verified,env:OIDC_EMAIL_VERIFIED_CLAIM"`
	ButtonText         string        `conf:"default:Sign in with OIDC,env:OIDC_BUTTON_TEXT"`
	StateExpiry        time.Duration `conf:"default:10m,env:OIDC_STATE_EXPIRY"`
	RequestTimeout     time.Duration `conf:"default:30s,env:OIDC_REQUEST_TIMEOUT"`
	AutoRedirect       bool          `conf:"default:false,env:OIDC_AUTO_REDIRECT"`
	VerifyEmail        bool          `conf:"default:false,env:OIDC_VERIFY_EMAIL"`
}

// AI configura Gemini y Cloud Vision y, opcionalmente, un modelo local
// servido por Ollama que se prueba primero (ADR-020). OllamaURL vacía
// desactiva la IA local.
type AI struct {
	OllamaURL     string
	OllamaModel   string        `conf:"default:gemma4:e2b"`
	OllamaTimeout time.Duration `conf:"default:60s"`
	GeminiAPIKey  Secret        `conf:"env:AI_GEMINI_API_KEY,mask"`
	VisionAPIKey  Secret        `conf:"env:AI_VISION_API_KEY,mask"`
	GeminiModel   string        `conf:"default:gemini-3.8-flash"`
	Country       string        `conf:"default:Spain"`
	Currency      string        `conf:"default:EUR"`
	PreferredShop string        `conf:"default:amazon"`
	Timeout       time.Duration `conf:"default:180s"`
}

// Search selecciona el motor de búsqueda (ADR-006).
type Search struct {
	Driver      string `conf:"default:database"`
	Meilisearch Meilisearch
}

// Meilisearch configura el motor externo.
type Meilisearch struct {
	Host    string `conf:"default:http://localhost:7700"`
	APIKey  Secret `conf:"env:SEARCH_MEILISEARCH_API_KEY,mask"`
	Index   string `conf:"default:bravohome_entities"`
	MaxHits int    `conf:"default:1000"`
}

// Validate obliga a usar https si el host no es loopback ni red privada
// (RFC 1918 / RFC 4193): la API key viaja en cada petición.
func (m Meilisearch) Validate() error {
	u, err := url.Parse(m.Host)
	if err != nil || u.Host == "" {
		return fmt.Errorf("SEARCH_MEILISEARCH_HOST: invalid URL")
	}
	switch u.Scheme {
	case "https":
		return nil
	case "http":
	default:
		return fmt.Errorf("SEARCH_MEILISEARCH_HOST: scheme must be http or https")
	}
	host := u.Hostname()
	if host == "localhost" {
		return nil
	}
	if ip := net.ParseIP(host); ip != nil && (ip.IsLoopback() || ip.IsPrivate()) {
		return nil
	}
	return fmt.Errorf("SEARCH_MEILISEARCH_HOST: https is required for non-local hosts")
}

// LabelMaker configura el render e impresión de etiquetas.
type LabelMaker struct {
	Width                 int     `conf:"default:526"`
	Height                int     `conf:"default:200"`
	Padding               int     `conf:"default:32"`
	Margin                int     `conf:"default:32"`
	FontSize              float64 `conf:"default:32.0"`
	DynamicLength         bool    `conf:"default:true"`
	PrintCommand          string
	AdditionalInformation string
	LabelServiceURL       string        `conf:"env:LABEL_MAKER_LABEL_SERVICE_URL"`
	LabelServiceTimeout   time.Duration `conf:"default:30s"`
	RegularFontPath       string
	BoldFontPath          string
}

// Thumbnail configura las miniaturas.
type Thumbnail struct {
	Enabled bool `conf:"default:true"`
	Width   int  `conf:"default:500"`
	Height  int  `conf:"default:500"`
}

// Barcode configura las fuentes de códigos de barras.
type Barcode struct {
	TokenBarcodespider   Secret `conf:"mask"`
	OpenFoodFactsContact string
}

// ImageSearch configura la búsqueda de fotos por descripción: Wikipedia y
// Commons (sin clave) y, opcionalmente, una instancia propia de SearXNG
// con el formato json activado.
type ImageSearch struct {
	Wikimedia  bool `conf:"default:true"`
	SearxngURL string
}

// Mailer configura SMTP.
type Mailer struct {
	Host     string
	Port     int `conf:"default:587"`
	Username string
	Password Secret `conf:"mask"`
	From     string
}

// Enabled indica si hay SMTP configurado.
func (m Mailer) Enabled() bool { return m.Host != "" && m.From != "" }

// Notifier configura la guardia SSRF de notifiers (Shoutrrr).
type Notifier struct {
	AllowNets          []string
	BlockNets          []string
	BlockLocalhost     bool     `conf:"default:true"`
	BlockLocalNets     bool     `conf:"default:false"`
	BlockBogonNets     bool     `conf:"default:true"`
	BlockCloudMetadata bool     `conf:"default:true"`
	DNS64Nets          []string `conf:"default:64:ff9b::/96;64:ff9b:1::/48,env:NOTIFIER_DNS64_NETS"`
}

// Otel configura OpenTelemetry.
type Otel struct {
	Enabled               bool   `conf:"default:false"`
	ServiceName           string `conf:"default:bravohome"`
	Exporter              string `conf:"default:otlp"`
	Endpoint              string
	Protocol              string        `conf:"default:grpc"`
	Headers               Secret        `conf:"mask"`
	MetricsInterval       time.Duration `conf:"default:15s"`
	SampleRate            float64       `conf:"default:1.0"`
	Insecure              bool          `conf:"default:false"`
	EnableMetrics         bool          `conf:"default:true"`
	EnableLogging         bool          `conf:"default:true"`
	EnableDatabaseTracing bool          `conf:"default:true"`
	EnableHTTPTracing     bool          `conf:"default:true,env:OTEL_ENABLE_HTTP_TRACING"`
	ProxyEnabled          bool          `conf:"default:true"`
}

// ErrHelp indica que se pidió --help o --version; el texto ya está impreso.
var ErrHelp = errors.New("config: help requested")

// IsProduction indica si el modo es producción.
func (c *Config) IsProduction() bool { return c.Mode == ModeProduction }

// Validate comprueba las reglas que bloquean el arranque.
func (c *Config) Validate() error {
	var errs []error
	if c.Mode != ModeDevelopment && c.Mode != ModeProduction {
		errs = append(errs, fmt.Errorf("MODE must be %q or %q", ModeDevelopment, ModeProduction))
	}
	if n := len(c.Auth.APIKeyPepper.Reveal()); n < MinAPIKeyPepperBytes {
		errs = append(errs, fmt.Errorf("AUTH_API_KEY_PEPPER is required and must be at least %d bytes (got %d)", MinAPIKeyPepperBytes, n))
	}
	switch c.Database.Driver {
	case "sqlite3":
	case "postgres":
		if c.Database.Host == "" || c.Database.Database == "" {
			errs = append(errs, errors.New("DATABASE_HOST and DATABASE_DATABASE are required for postgres"))
		}
	default:
		errs = append(errs, fmt.Errorf("DATABASE_DRIVER must be sqlite3 or postgres"))
	}
	switch c.Search.Driver {
	case "database":
	case "meilisearch":
		if err := c.Search.Meilisearch.Validate(); err != nil {
			errs = append(errs, err)
		}
	default:
		errs = append(errs, errors.New("SEARCH_DRIVER must be database or meilisearch"))
	}
	if c.AI.OllamaURL != "" {
		if u, err := url.Parse(c.AI.OllamaURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			errs = append(errs, errors.New("AI_OLLAMA_URL must be an http(s) URL"))
		}
		if strings.TrimSpace(c.AI.OllamaModel) == "" || c.AI.OllamaTimeout <= 0 {
			errs = append(errs, errors.New("AI_OLLAMA_MODEL and a positive AI_OLLAMA_TIMEOUT are required with AI_OLLAMA_URL"))
		}
	}
	if c.Web.MaxUploadSize <= 0 || c.Web.MaxImportSize <= 0 {
		errs = append(errs, errors.New("WEB_MAX_UPLOAD_SIZE and WEB_MAX_IMPORT_SIZE must be positive"))
	}
	if c.Auth.RateLimit.Enabled && (c.Auth.RateLimit.MaxAttempts < 1 || c.Auth.RateLimit.Window <= 0 ||
		c.Auth.RateLimit.BaseBackoff <= 0 || c.Auth.RateLimit.MaxBackoff < c.Auth.RateLimit.BaseBackoff) {
		errs = append(errs, errors.New("AUTH_RATE_LIMIT_* values are inconsistent"))
	}
	if c.OIDC.Enabled {
		if c.OIDC.IssuerURL == "" || c.OIDC.ClientID == "" {
			errs = append(errs, errors.New("OIDC_ISSUER_URL and OIDC_CLIENT_ID are required when OIDC is enabled"))
		}
		if c.Options.Hostname == "" {
			errs = append(errs, errors.New("OPTIONS_HOSTNAME is required for the OIDC callback URL"))
		}
	} else if !c.Options.AllowLocalLogin {
		errs = append(errs, errors.New("OPTIONS_ALLOW_LOCAL_LOGIN=false requires OIDC to be enabled"))
	}
	for _, n := range append(append([]string{}, c.Notifier.AllowNets...), append(c.Notifier.BlockNets, c.Notifier.DNS64Nets...)...) {
		if _, _, err := net.ParseCIDR(strings.TrimSpace(n)); err != nil {
			errs = append(errs, fmt.Errorf("NOTIFIER_*_NETS: invalid CIDR %q", n))
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("config: %w", errors.Join(errs...))
	}
	return nil
}

// String devuelve la configuración con los secretos enmascarados.
func (c *Config) String() string {
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return "config: " + err.Error()
	}
	return string(b)
}
