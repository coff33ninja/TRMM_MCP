// Package config loads, merges and validates trmm-mcp settings.
//
// Precedence (lowest to highest): built-in defaults, TOML file, environment
// variables, command line flags (applied by main).
package config

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
)

// Environment variables understood by Load.
const (
	EnvConfig            = "TRMM_MCP_CONFIG"
	EnvConfigAlt         = "TRMM_CONFIG"
	EnvBaseURL           = "TRMM_BASE_URL"
	EnvAPIKey            = "TRMM_API_KEY"
	EnvTimeout           = "TRMM_TIMEOUT"
	EnvTransport         = "TRMM_TRANSPORT"
	EnvHTTPAddr          = "TRMM_HTTP_ADDR"
	EnvHTTPAuthToken     = "TRMM_HTTP_AUTH_TOKEN"
	EnvAllowWrite        = "TRMM_ALLOW_WRITE"
	EnvInsecure          = "TRMM_INSECURE_SKIP_VERIFY"
	EnvAllowInsecureHTTP = "TRMM_ALLOW_INSECURE_HTTP"
	EnvLogLevel          = "TRMM_LOG_LEVEL"
)

// DefaultFileName is looked up in the working directory when no path is given.
const DefaultFileName = "trmm-mcp.toml"

// Config is the full server configuration.
type Config struct {
	Server   Server   `toml:"server"`
	Tactical Tactical `toml:"tactical"`
	Logging  Logging  `toml:"logging"`
}

// Server controls the MCP transport.
type Server struct {
	// Transport is "stdio" (default) or "http" (Streamable HTTP).
	Transport string `toml:"transport"`
	// HTTPAddr is the listen address used when Transport is "http".
	HTTPAddr string `toml:"http_addr"`
	// HTTPAuthToken protects MCP HTTP routes. Prefer TRMM_HTTP_AUTH_TOKEN for deployment secrets.
	HTTPAuthToken string `toml:"http_auth_token"`
	// Stateless makes the HTTP transport sessionless.
	Stateless bool `toml:"stateless"`
	// JSONResponse makes the HTTP transport return application/json instead of SSE.
	JSONResponse bool `toml:"json_response"`
}

// Tactical holds connection and safety settings for the RMM instance.
type Tactical struct {
	BaseURL            string   `toml:"base_url"`
	APIKey             string   `toml:"api_key"`
	APIKeyFile         string   `toml:"api_key_file"`
	Timeout            Duration `toml:"timeout"`
	InsecureSkipVerify bool     `toml:"insecure_skip_verify"`
	AllowInsecureHTTP  bool     `toml:"allow_insecure_http"`
	// AllowWrite registers the tools that change state on agents.
	AllowWrite bool `toml:"allow_write"`
	// DefaultLimit is the row cap for list tools when the caller does not set one.
	DefaultLimit int `toml:"default_limit"`
	// MaxOutputBytes caps a single tool result.
	MaxOutputBytes int `toml:"max_output_bytes"`
}

// Logging controls diagnostics written to stderr (or a file).
type Logging struct {
	Level string `toml:"level"`
	File  string `toml:"file"`
}

// Duration is a time.Duration that TOML can express as "90s" or "90".
type Duration time.Duration

// Duration returns the value as a time.Duration.
func (d Duration) Duration() time.Duration { return time.Duration(d) }

func (d Duration) String() string { return time.Duration(d).String() }

// UnmarshalText implements encoding.TextUnmarshaler for TOML.
func (d *Duration) UnmarshalText(text []byte) error {
	s := strings.TrimSpace(string(text))
	if s == "" {
		return nil
	}
	v, err := ParseDuration(s)
	if err != nil {
		return err
	}
	*d = Duration(v)
	return nil
}

// ParseDuration accepts Go duration strings and bare integers (seconds).
func ParseDuration(s string) (time.Duration, error) {
	if n, err := strconv.Atoi(strings.TrimSpace(s)); err == nil {
		return time.Duration(n) * time.Second, nil
	}
	return time.ParseDuration(strings.TrimSpace(s))
}

// Default returns the built-in configuration.
func Default() Config {
	return Config{
		Server: Server{
			Transport: "stdio",
			HTTPAddr:  "127.0.0.1:8099",
		},
		Tactical: Tactical{
			Timeout:        Duration(2 * time.Minute),
			AllowWrite:     false,
			DefaultLimit:   40,
			MaxOutputBytes: 48000,
		},
		Logging: Logging{Level: "info"},
	}
}

// Load resolves the config path, decodes the file (if any), applies
// environment overrides and validates the result. The returned path is empty
// when no config file was found and only defaults/environment are in play.
func Load(explicit string) (Config, string, error) {
	cfg := Default()

	path, err := Find(explicit)
	if err != nil {
		return cfg, "", err
	}
	if path != "" {
		if _, err := toml.DecodeFile(path, &cfg); err != nil {
			return cfg, path, fmt.Errorf("read config %s: %w", path, err)
		}
		if cfg.Tactical.APIKeyFile != "" && strings.TrimSpace(cfg.Tactical.APIKey) == "" {
			keyPath := cfg.Tactical.APIKeyFile
			if !filepath.IsAbs(keyPath) {
				keyPath = filepath.Join(filepath.Dir(path), keyPath)
			}
			key, err := readFirstLine(keyPath)
			if err != nil {
				return cfg, path, fmt.Errorf("read api_key_file %s: %w", keyPath, err)
			}
			cfg.Tactical.APIKey = key
		}
	}

	if err := cfg.applyEnv(); err != nil {
		return cfg, path, err
	}
	if err := cfg.Validate(); err != nil {
		return cfg, path, err
	}
	return cfg, path, nil
}

// Find returns the config file to use. An explicitly requested path (flag or
// environment) must exist; implicit lookups are allowed to miss.
func Find(explicit string) (string, error) {
	candidates := []struct {
		path     string
		required bool
	}{
		{explicit, true},
		{os.Getenv(EnvConfig), true},
		{os.Getenv(EnvConfigAlt), true},
	}
	if wd, err := os.Getwd(); err == nil {
		candidates = append(candidates, struct {
			path     string
			required bool
		}{filepath.Join(wd, DefaultFileName), false})
	}
	if dir, err := os.UserConfigDir(); err == nil {
		candidates = append(candidates, struct {
			path     string
			required bool
		}{filepath.Join(dir, "trmm-mcp", "config.toml"), false})
	}

	for _, c := range candidates {
		if strings.TrimSpace(c.path) == "" {
			continue
		}
		if pathExists(c.path) {
			return c.path, nil
		}
		if c.required {
			return "", fmt.Errorf("config file %s does not exist", c.path)
		}
	}
	return "", nil
}

func pathExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func readFirstLine(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			return line, nil
		}
	}
	return "", errors.New("file is empty")
}

func (c *Config) applyEnv() error {
	if v := strings.TrimSpace(os.Getenv(EnvBaseURL)); v != "" {
		c.Tactical.BaseURL = v
	}
	if v := strings.TrimSpace(os.Getenv(EnvAPIKey)); v != "" {
		c.Tactical.APIKey = v
	}
	if v := strings.TrimSpace(os.Getenv(EnvTimeout)); v != "" {
		d, err := ParseDuration(v)
		if err != nil {
			return fmt.Errorf("%s=%q is not a duration: %w", EnvTimeout, v, err)
		}
		c.Tactical.Timeout = Duration(d)
	}
	if v := strings.TrimSpace(os.Getenv(EnvTransport)); v != "" {
		c.Server.Transport = v
	}
	if v := strings.TrimSpace(os.Getenv(EnvHTTPAddr)); v != "" {
		c.Server.HTTPAddr = v
	}
	if v := strings.TrimSpace(os.Getenv(EnvHTTPAuthToken)); v != "" {
		c.Server.HTTPAuthToken = v
	}
	if v := strings.TrimSpace(os.Getenv(EnvLogLevel)); v != "" {
		c.Logging.Level = v
	}
	if v := strings.TrimSpace(os.Getenv(EnvAllowWrite)); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return fmt.Errorf("%s=%q is not a boolean: %w", EnvAllowWrite, v, err)
		}
		c.Tactical.AllowWrite = b
	}
	if v := strings.TrimSpace(os.Getenv(EnvInsecure)); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return fmt.Errorf("%s=%q is not a boolean: %w", EnvInsecure, v, err)
		}
		c.Tactical.InsecureSkipVerify = b
	}
	if v := strings.TrimSpace(os.Getenv(EnvAllowInsecureHTTP)); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return fmt.Errorf("%s=%q is not a boolean: %w", EnvAllowInsecureHTTP, v, err)
		}
		c.Tactical.AllowInsecureHTTP = b
	}
	return nil
}

// isLoopbackHost reports whether the listener host is explicitly loopback.
func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// Standalone returns defaults and transport-only environment settings for
// running project/release tools without loading a Tactical RMM configuration.
func Standalone() (Config, error) {
	c := Default()
	if v := strings.TrimSpace(os.Getenv(EnvTransport)); v != "" {
		c.Server.Transport = v
	}
	if v := strings.TrimSpace(os.Getenv(EnvHTTPAddr)); v != "" {
		c.Server.HTTPAddr = v
	}
	if v := strings.TrimSpace(os.Getenv(EnvHTTPAuthToken)); v != "" {
		c.Server.HTTPAuthToken = v
	}
	if v := strings.TrimSpace(os.Getenv(EnvLogLevel)); v != "" {
		c.Logging.Level = v
	}
	if err := c.ValidateServer(); err != nil {
		return c, err
	}
	switch strings.ToLower(strings.TrimSpace(c.Logging.Level)) {
	case "", "info":
		c.Logging.Level = "info"
	case "debug", "warn", "error":
		c.Logging.Level = strings.ToLower(strings.TrimSpace(c.Logging.Level))
	default:
		return c, fmt.Errorf("logging.level %q must be debug, info, warn or error", c.Logging.Level)
	}
	return c, nil
}

// ValidateServer validates only MCP transport settings. It is used by
// standalone mode, which deliberately does not load or validate API adapters.
func (c *Config) ValidateServer() error {
	c.Server.Transport = strings.ToLower(strings.TrimSpace(c.Server.Transport))
	c.Server.HTTPAuthToken = strings.TrimSpace(c.Server.HTTPAuthToken)
	if c.Server.Transport == "" {
		c.Server.Transport = "stdio"
	}
	switch c.Server.Transport {
	case "stdio":
	case "http":
		if host, _, err := net.SplitHostPort(c.Server.HTTPAddr); err != nil {
			return fmt.Errorf("server.http_addr %q must be host:port: %w", c.Server.HTTPAddr, err)
		} else if !isLoopbackHost(host) && len(c.Server.HTTPAuthToken) < 32 {
			return errors.New("server.http_auth_token must contain at least 32 characters when server.http_addr is not loopback")
		}
	default:
		return fmt.Errorf("server.transport %q must be \"stdio\" or \"http\"", c.Server.Transport)
	}
	return nil
}

// Validate checks the full configuration and normalises a few values.
func (c *Config) Validate() error {
	if err := c.ValidateServer(); err != nil {
		return err
	}
	c.Tactical.BaseURL = strings.TrimRight(strings.TrimSpace(c.Tactical.BaseURL), "/")
	c.Tactical.APIKey = strings.TrimSpace(c.Tactical.APIKey)
	if c.Tactical.BaseURL == "" {
		return fmt.Errorf("tactical.base_url is not set: run `trmm-mcp -init` to create a config, or set %s", EnvBaseURL)
	}
	u, err := url.Parse(c.Tactical.BaseURL)
	if err != nil {
		return fmt.Errorf("tactical.base_url %q is not a valid URL: %w", c.Tactical.BaseURL, err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("tactical.base_url %q must start with http:// or https://", c.Tactical.BaseURL)
	}
	if u.Host == "" {
		return fmt.Errorf("tactical.base_url %q has no host", c.Tactical.BaseURL)
	}
	if u.Scheme == "http" && !c.Tactical.AllowInsecureHTTP {
		return fmt.Errorf("tactical.base_url uses plaintext HTTP; set tactical.allow_insecure_http = true or %s=true only on a trusted network", EnvAllowInsecureHTTP)
	}
	if p := strings.TrimRight(u.Path, "/"); strings.HasSuffix(p, "/api/v3") || strings.HasSuffix(p, "/api") {
		return fmt.Errorf("tactical.base_url %q must point at the API root (https://api.example.com), without /api", c.Tactical.BaseURL)
	}
	if c.Tactical.APIKey == "" {
		return fmt.Errorf("tactical.api_key is not set: add it to the config, use api_key_file, or set %s", EnvAPIKey)
	}
	if c.Tactical.Timeout <= 0 {
		c.Tactical.Timeout = Duration(2 * time.Minute)
	}
	if c.Tactical.DefaultLimit <= 0 {
		c.Tactical.DefaultLimit = 40
	}
	if c.Tactical.DefaultLimit > MaxLimit {
		c.Tactical.DefaultLimit = MaxLimit
	}
	if c.Tactical.MaxOutputBytes < 4096 {
		c.Tactical.MaxOutputBytes = 4096
	}
	if c.Tactical.MaxOutputBytes > 4<<20 {
		c.Tactical.MaxOutputBytes = 4 << 20
	}

	switch strings.ToLower(strings.TrimSpace(c.Logging.Level)) {
	case "", "info":
		c.Logging.Level = "info"
	case "debug", "warn", "error":
		c.Logging.Level = strings.ToLower(strings.TrimSpace(c.Logging.Level))
	default:
		return fmt.Errorf("logging.level %q must be debug, info, warn or error", c.Logging.Level)
	}
	return nil
}

// MaxLimit is the hard cap for list tool row counts.
const MaxLimit = 500

// Init writes an example config file and returns its path.
func Init(path string, force bool) (string, error) {
	if strings.TrimSpace(path) == "" {
		wd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		path = filepath.Join(wd, DefaultFileName)
	}
	if pathExists(path) && !force {
		return path, fmt.Errorf("%s already exists (use -force to overwrite)", path)
	}
	if dir := filepath.Dir(path); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return path, err
		}
	}
	if err := os.WriteFile(path, []byte(ExampleTOML), 0o600); err != nil {
		return path, err
	}
	return path, nil
}

// ExampleTOML is written by -init. It contains no credentials.
const ExampleTOML = `# trmm-mcp configuration
# Docs: https://github.com/coff33ninja/trmm-mcp

[server]
# stdio works with Claude Desktop, Codex, OpenCode and most MCP clients.
# Use "http" to serve Streamable HTTP instead.
transport = "stdio"

# Only used when transport = "http".
http_addr = "127.0.0.1:8099"
# Required for non-loopback listeners and recommended for tunnels (minimum 32 characters).
http_auth_token = ""
stateless = false
json_response = false

[tactical]
# Point this at the API host, not the web UI. Usually the api. subdomain:
#   https://api.example.com
# A path prefix such as https://example.com/api is also supported.
base_url = "https://api.example.com"

# Create a key in Tactical: Settings > Global Settings > API Keys.
# The key inherits the permissions of the user it is attached to.
api_key = ""

# Alternative: read the key from a file (first non-empty line).
# api_key_file = "C:/path/to/api_key.txt"

# Timeout for a single API request. Long-running commands use a larger
# deadline computed from their own timeout parameter.
timeout = "120s"

# Only enable for self-signed certificates on a trusted network.
insecure_skip_verify = false

# Plain HTTP sends the API key without TLS. Only enable on a trusted network.
allow_insecure_http = false

# Set true only when state-changing tools are intentionally required.
# The default is read-only.
allow_write = false

# Default row cap for list tools. Callers can ask for up to 500.
default_limit = 40

# Maximum characters returned by a single tool call.
max_output_bytes = 48000

[logging]
# debug, info, warn or error. Diagnostics always go to stderr so stdio
# transport stays clean.
level = "info"

# Optional log file (appended). Leave empty for stderr.
file = ""
`
