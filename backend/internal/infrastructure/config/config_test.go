package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const goodPepper = "0123456789abcdef0123456789abcdef!!"

// isolate deja el entorno sin variables BRAVOHOME_* y sin .env en el
// directorio actual, para que los tests no dependan de la máquina.
func isolate(t *testing.T) {
	t.Helper()
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(k, Prefix+"_") {
			t.Setenv(k, "")
			_ = os.Unsetenv(k)
		}
	}
	t.Chdir(t.TempDir())
}

func TestLoadDefaults(t *testing.T) {
	isolate(t)
	t.Setenv("BRAVOHOME_AUTH_API_KEY_PEPPER", goodPepper)

	cfg, err := Load("test")

	if err != nil {
		t.Fatal(err)
	}
	checks := map[string]bool{
		"web port 7745":          cfg.Web.Port == 7745,
		"sqlite default":         cfg.Database.Driver == "sqlite3",
		"rate limit 5":           cfg.Auth.RateLimit.MaxAttempts == 5,
		"backoff 10s..5m":        cfg.Auth.RateLimit.BaseBackoff.String() == "10s" && cfg.Auth.RateLimit.MaxBackoff.String() == "5m0s",
		"dns64 defaults":         len(cfg.Notifier.DNS64Nets) == 2 && cfg.Notifier.DNS64Nets[1] == "64:ff9b:1::/48",
		"oidc scope":             cfg.OIDC.Scope == "openid profile email",
		"allow registration":     cfg.Options.AllowRegistration,
		"max body 11 MB":         cfg.Web.MaxBodyBytes() == 11<<20,
		"max import body 1025MB": cfg.Web.MaxImportBodyBytes() == 1025<<20,
		"demo password":          cfg.DemoPassword.Reveal() == "demodemo",
		"local ai off":           cfg.AI.OllamaURL == "" && cfg.AI.OllamaModel == "gemma4:e2b" && cfg.AI.OllamaTimeout.String() == "1m0s",
	}
	for name, ok := range checks {
		if !ok {
			t.Errorf("%s: unexpected value", name)
		}
	}
}

// Gate Fase 3: el arranque se bloquea si el pepper tiene menos de 32 bytes.
func TestLoadRejectsShortPepper(t *testing.T) {
	for _, pepper := range []string{"", "short", strings.Repeat("x", 31)} {
		t.Run(fmt.Sprintf("len=%d", len(pepper)), func(t *testing.T) {
			isolate(t)
			t.Setenv("BRAVOHOME_AUTH_API_KEY_PEPPER", pepper)

			_, err := Load("test")

			if err == nil || !strings.Contains(err.Error(), "AUTH_API_KEY_PEPPER") {
				t.Fatalf("expected pepper error, got %v", err)
			}
		})
	}
}

func TestFileSecretTakesPrecedence(t *testing.T) {
	isolate(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "pepper")
	if err := os.WriteFile(path, []byte(goodPepper+"-from-file\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BRAVOHOME_AUTH_API_KEY_PEPPER", "plain-value-that-is-long-enough-32b")
	t.Setenv("BRAVOHOME_AUTH_API_KEY_PEPPER_FILE", path)

	cfg, err := Load("test")

	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.Auth.APIKeyPepper.Reveal(); got != goodPepper+"-from-file" {
		t.Fatalf("pepper = %q", got)
	}
}

func TestMissingSecretFileFails(t *testing.T) {
	isolate(t)
	t.Setenv("BRAVOHOME_AUTH_API_KEY_PEPPER_FILE", filepath.Join(t.TempDir(), "nope"))

	if _, err := Load("test"); err == nil {
		t.Fatal("expected error")
	}
}

func TestDotEnvDoesNotOverrideEnvironment(t *testing.T) {
	isolate(t)
	env := filepath.Join(t.TempDir(), "custom.env")
	content := "# comentario\nexport BRAVOHOME_WEB_PORT=9000\nBRAVOHOME_AUTH_API_KEY_PEPPER=\"" + goodPepper + "\"\nBRAVOHOME_LOG_LEVEL=debug # nivel\n"
	if err := os.WriteFile(env, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(EnvFileVar, env)
	t.Setenv("BRAVOHOME_WEB_PORT", "8000")

	cfg, err := Load("test")

	if err != nil {
		t.Fatal(err)
	}
	if cfg.Web.Port != 8000 || cfg.Log.Level != "debug" || cfg.Auth.APIKeyPepper.Reveal() != goodPepper {
		t.Fatalf("port=%d level=%q", cfg.Web.Port, cfg.Log.Level)
	}
}

func TestSecretsAreRedacted(t *testing.T) {
	isolate(t)
	t.Setenv("BRAVOHOME_AUTH_API_KEY_PEPPER", goodPepper)
	t.Setenv("BRAVOHOME_DATABASE_PASSWORD", "db-super-secret")
	t.Setenv("BRAVOHOME_OIDC_CLIENT_SECRET", "oidc-super-secret")
	t.Setenv("BRAVOHOME_AI_GEMINI_API_KEY", "gemini-super-secret")
	cfg, err := Load("test")
	if err != nil {
		t.Fatal(err)
	}

	raw, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	outputs := []string{string(raw), cfg.String(), fmt.Sprintf("%v %+v %#v", cfg, *cfg, cfg.Auth)}

	for _, out := range outputs {
		for _, secret := range []string{goodPepper, "db-super-secret", "oidc-super-secret", "gemini-super-secret", "demodemo"} {
			if strings.Contains(out, secret) {
				t.Fatalf("secret %q leaked in %q", secret, out)
			}
		}
	}
	if !strings.Contains(string(raw), Redacted) {
		t.Fatal("expected [REDACTED] marker")
	}
}

func TestValidateRules(t *testing.T) {
	base := func() Config {
		var c Config
		c.Mode = ModeDevelopment
		c.Auth.APIKeyPepper = goodPepper
		c.Database.Driver = "sqlite3"
		c.Search.Driver = "database"
		c.Web.MaxUploadSize, c.Web.MaxImportSize = 10, 1024
		c.Options.AllowLocalLogin = true
		return c
	}
	cases := map[string]func(c *Config){
		"bad mode":         func(c *Config) { c.Mode = "staging" },
		"bad driver":       func(c *Config) { c.Database.Driver = "mysql" },
		"postgres no host": func(c *Config) { c.Database.Driver = "postgres" },
		"meili public http": func(c *Config) {
			c.Search.Driver = "meilisearch"
			c.Search.Meilisearch.Host = "http://search.example.com"
		},
		"oidc incomplete": func(c *Config) { c.OIDC.Enabled = true },
		"no login method": func(c *Config) { c.Options.AllowLocalLogin = false },
		"bad cidr":        func(c *Config) { c.Notifier.BlockNets = []string{"10.0.0.0/33"} },
		"ollama bad url":  func(c *Config) { c.AI.OllamaURL = "ollama:11434" },
		"ollama no model": func(c *Config) { c.AI.OllamaURL, c.AI.OllamaTimeout = "http://ollama:11434", 1 },
		"rate limit inverted": func(c *Config) {
			c.Auth.RateLimit = RateLimit{Enabled: true, MaxAttempts: 5, Window: 1, BaseBackoff: 10, MaxBackoff: 5}
		},
	}
	ok := base()
	if err := ok.Validate(); err != nil {
		t.Fatalf("base config: %v", err)
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			c := base()
			mutate(&c)
			if err := c.Validate(); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}

func TestMeilisearchTLSPolicy(t *testing.T) {
	cases := map[string]bool{
		"http://localhost:7700":     true,
		"http://127.0.0.1:7700":     true,
		"http://192.168.1.10:7700":  true,
		"http://[fd00::1]:7700":     true,
		"https://search.example.io": true,
		"http://search.example.io":  false,
		"http://8.8.8.8:7700":       false,
		"ftp://localhost":           false,
		"not a url":                 false,
	}
	for host, want := range cases {
		err := Meilisearch{Host: host}.Validate()
		if (err == nil) != want {
			t.Errorf("%s: err=%v want ok=%v", host, err, want)
		}
	}
}

func TestPostgresDSNEscapesCredentials(t *testing.T) {
	d := Database{Driver: "postgres", Host: "db", Port: 5432, Username: "bh", Password: "p@ss:w/rd", Database: "bravohome", SslMode: "require"}

	dsn := d.DSN()

	if !strings.HasPrefix(dsn, "postgres://bh:p%40ss%3Aw%2Frd@db:5432/bravohome?") || !strings.Contains(dsn, "sslmode=require") {
		t.Fatalf("dsn = %s", dsn)
	}
}
