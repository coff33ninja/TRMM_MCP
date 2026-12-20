package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDefaultIsValidShape(t *testing.T) {
	cfg := Default()
	if cfg.Server.Transport != "stdio" {
		t.Fatalf("default transport = %q, want stdio", cfg.Server.Transport)
	}
	if cfg.Tactical.AllowWrite {
		t.Fatal("write tools must be disabled by default")
	}
	if cfg.Tactical.Timeout.Duration() != 2*time.Minute {
		t.Fatalf("default timeout = %s", cfg.Tactical.Timeout)
	}
	if cfg.Tactical.AllowInsecureHTTP {
		t.Fatal("plaintext HTTP must be disabled by default")
	}
}

func TestValidateNormalises(t *testing.T) {
	cfg := Default()
	cfg.Tactical.BaseURL = "  https://api.example.com/  "
	cfg.Tactical.APIKey = "  secret  "
	cfg.Logging.Level = "DEBUG"
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if cfg.Tactical.BaseURL != "https://api.example.com" {
		t.Fatalf("base url = %q", cfg.Tactical.BaseURL)
	}
	if cfg.Tactical.APIKey != "secret" {
		t.Fatalf("api key = %q", cfg.Tactical.APIKey)
	}
	if cfg.Logging.Level != "debug" {
		t.Fatalf("log level = %q", cfg.Logging.Level)
	}
}

func TestPlainHTTPRequiresExplicitOptIn(t *testing.T) {
	cfg := Default()
	cfg.Tactical.BaseURL = "http://api.example.com"
	cfg.Tactical.APIKey = "test-key"
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "allow_insecure_http") {
		t.Fatalf("expected plaintext HTTP to require explicit opt-in, got %v", err)
	}

	cfg.Tactical.AllowInsecureHTTP = true
	if err := cfg.Validate(); err != nil {
		t.Fatalf("explicit plaintext HTTP opt-in should validate: %v", err)
	}
}

func TestLoadPlainHTTPOptInFromEnvironment(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte("[tactical]\nbase_url = \"https://api.example.com\"\napi_key = \"test-key\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(EnvBaseURL, "http://api.example.com")
	t.Setenv(EnvAllowInsecureHTTP, "true")

	cfg, _, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !cfg.Tactical.AllowInsecureHTTP {
		t.Fatal("environment opt-in was not applied")
	}
}

func TestHTTPRequiresBearerTokenOutsideLoopback(t *testing.T) {
	valid := func(addr, token string) Config {
		cfg := Default()
		cfg.Server.Transport = "http"
		cfg.Server.HTTPAddr = addr
		cfg.Server.HTTPAuthToken = token
		cfg.Tactical.BaseURL = "https://api.example.com"
		cfg.Tactical.APIKey = "test-key"
		return cfg
	}

	for _, addr := range []string{"127.0.0.1:8099", "localhost:8099", "[::1]:8099"} {
		cfg := valid(addr, "")
		if err := cfg.Validate(); err != nil {
			t.Errorf("loopback %q should not require token: %v", addr, err)
		}
	}

	cfg := valid("0.0.0.0:8099", "")
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "http_auth_token") {
		t.Fatalf("non-loopback listener without token should fail, got %v", err)
	}

	cfg = valid("0.0.0.0:8099", "too-short")
	if err := cfg.Validate(); err == nil {
		t.Fatal("short bearer token should be rejected")
	}

	cfg = valid("0.0.0.0:8099", strings.Repeat("s", 32))
	if err := cfg.Validate(); err != nil {
		t.Fatalf("non-loopback listener with token should pass: %v", err)
	}
}
func TestValidateRejects(t *testing.T) {
	cases := map[string]func(*Config){
		"missing base url": func(c *Config) { c.Tactical.BaseURL = ""; c.Tactical.APIKey = "k" },
		"missing api key":  func(c *Config) { c.Tactical.BaseURL = "https://api.example.com"; c.Tactical.APIKey = "" },
		"no scheme":        func(c *Config) { c.Tactical.BaseURL = "api.example.com"; c.Tactical.APIKey = "k" },
		"web ui path":      func(c *Config) { c.Tactical.BaseURL = "https://rmm.example.com/api"; c.Tactical.APIKey = "k" },
		"bad transport": func(c *Config) {
			c.Tactical.BaseURL = "https://api.example.com"
			c.Tactical.APIKey = "k"
			c.Server.Transport = "carrier-pigeon"
		},
		"bad log level": func(c *Config) {
			c.Tactical.BaseURL = "https://api.example.com"
			c.Tactical.APIKey = "k"
			c.Logging.Level = "loud"
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			cfg := Default()
			mutate(&cfg)
			if err := cfg.Validate(); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}

func TestLoadFileAndEnv(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "trmm-mcp.toml")
	toml := `
[server]
transport = "http"
http_addr = "0.0.0.0:9000"
http_auth_token = "0123456789abcdef0123456789abcdef"

[tactical]
base_url = "https://api.file.example"
api_key = "from-file"
timeout = "45s"
allow_write = false
default_limit = 12
max_output_bytes = 10000

[logging]
level = "warn"
`
	if err := os.WriteFile(path, []byte(toml), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Setenv(EnvAPIKey, "from-env")
	t.Setenv(EnvHTTPAuthToken, strings.Repeat("e", 32))
	cfg, gotPath, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if gotPath != path {
		t.Fatalf("path = %q", gotPath)
	}
	if cfg.Server.Transport != "http" || cfg.Server.HTTPAddr != "0.0.0.0:9000" {
		t.Fatalf("server = %+v", cfg.Server)
	}
	if cfg.Server.HTTPAuthToken != strings.Repeat("e", 32) {
		t.Fatalf("HTTP auth token env override failed")
	}
	if cfg.Tactical.BaseURL != "https://api.file.example" {
		t.Fatalf("base url = %q", cfg.Tactical.BaseURL)
	}
	if cfg.Tactical.APIKey != "from-env" {
		t.Fatalf("env should win over file, got %q", cfg.Tactical.APIKey)
	}
	if cfg.Tactical.AllowWrite {
		t.Fatal("allow_write should stay false")
	}
	if cfg.Tactical.Timeout.Duration() != 45*time.Second {
		t.Fatalf("timeout = %s", cfg.Tactical.Timeout)
	}
	if cfg.Tactical.DefaultLimit != 12 || cfg.Tactical.MaxOutputBytes != 10000 {
		t.Fatalf("limits = %d/%d", cfg.Tactical.DefaultLimit, cfg.Tactical.MaxOutputBytes)
	}
	if cfg.Logging.Level != "warn" {
		t.Fatalf("level = %q", cfg.Logging.Level)
	}
}

func TestLoadAPIKeyFile(t *testing.T) {
	dir := t.TempDir()
	keyPath := filepath.Join(dir, "key.txt")
	if err := os.WriteFile(keyPath, []byte("\n  abc123  \nsecond line\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfgPath := filepath.Join(dir, "trmm-mcp.toml")
	body := "[tactical]\nbase_url = \"https://api.example.com\"\napi_key_file = \"key.txt\"\n"
	if err := os.WriteFile(cfgPath, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, _, err := Load(cfgPath)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Tactical.APIKey != "abc123" {
		t.Fatalf("api key = %q", cfg.Tactical.APIKey)
	}
}

func TestFindExplicitMissing(t *testing.T) {
	if _, err := Find(filepath.Join(t.TempDir(), "nope.toml")); err == nil {
		t.Fatal("expected an error for a missing explicit config")
	}
}

func TestInit(t *testing.T) {
	t.Chdir(t.TempDir())
	path, err := Init("", false)
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "base_url") {
		t.Fatal("example config looks wrong")
	}
	if _, err := Init(path, false); err == nil {
		t.Fatal("expected refusal to overwrite")
	}
	if _, err := Init(path, true); err != nil {
		t.Fatalf("force overwrite: %v", err)
	}
}

func TestParseDuration(t *testing.T) {
	cases := map[string]time.Duration{
		"30":   30 * time.Second,
		"90s":  90 * time.Second,
		"2m":   2 * time.Minute,
		"1500": 1500 * time.Second,
	}
	for in, want := range cases {
		got, err := ParseDuration(in)
		if err != nil {
			t.Fatalf("%q: %v", in, err)
		}
		if got != want {
			t.Fatalf("%q = %s, want %s", in, got, want)
		}
	}
	if _, err := ParseDuration("soon"); err == nil {
		t.Fatal("expected an error")
	}
}

func TestStandaloneDoesNotRequireTacticalCredentials(t *testing.T) {
	t.Setenv(EnvTransport, "")
	t.Setenv(EnvHTTPAddr, "")
	t.Setenv(EnvHTTPAuthToken, "")
	t.Setenv(EnvLogLevel, "")
	cfg, err := Standalone()
	if err != nil {
		t.Fatalf("Standalone: %v", err)
	}
	if cfg.Tactical.BaseURL != "" || cfg.Tactical.APIKey != "" {
		t.Fatalf("standalone mode unexpectedly populated Tactical credentials")
	}
	if cfg.Server.Transport != "stdio" {
		t.Fatalf("transport = %q, want stdio", cfg.Server.Transport)
	}
}

func TestStandaloneRequiresBearerTokenForNonLoopbackHTTP(t *testing.T) {
	t.Setenv(EnvTransport, "http")
	t.Setenv(EnvHTTPAddr, "0.0.0.0:8099")
	t.Setenv(EnvHTTPAuthToken, "")
	if _, err := Standalone(); err == nil || !strings.Contains(err.Error(), "http_auth_token") {
		t.Fatalf("expected HTTP auth validation error, got %v", err)
	}
	t.Setenv(EnvHTTPAuthToken, "01234567890123456789012345678901")
	cfg, err := Standalone()
	if err != nil {
		t.Fatalf("Standalone with token: %v", err)
	}
	if cfg.Server.HTTPAuthToken == "" {
		t.Fatal("HTTP auth token was not loaded")
	}
}
