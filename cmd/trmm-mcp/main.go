package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/coff33ninja/trmm-mcp/internal/config"
	"github.com/coff33ninja/trmm-mcp/internal/server"
	"github.com/coff33ninja/trmm-mcp/internal/trmm"
	"github.com/coff33ninja/trmm-mcp/internal/updatercli"
	"github.com/coff33ninja/trmm-mcp/internal/version"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "functions" {
		if err := runFunctions(os.Args[2:], os.Stdin, os.Stdout, os.Stderr); err != nil {
			fmt.Fprintln(os.Stderr, "trmm-mcp functions:", err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "update" {
		if err := updatercli.Run(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "trmm-mcp update:", err)
			os.Exit(1)
		}
		return
	}
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "trmm-mcp:", err)
		os.Exit(1)
	}
}

func run() error {
	var (
		configPath  string
		transport   string
		addr        string
		logLevel    string
		check       bool
		initConfig  bool
		force       bool
		showVersion bool
		standalone  bool
	)
	flag.StringVar(&configPath, "config", "", "path to trmm-mcp.toml (default: ./trmm-mcp.toml, then the user config directory)")
	flag.StringVar(&transport, "transport", "", "override server.transport: stdio or http")
	flag.StringVar(&addr, "addr", "", "override server.http_addr when using the http transport")
	flag.StringVar(&logLevel, "log-level", "", "override logging.level: debug, info, warn or error")
	flag.BoolVar(&check, "check", false, "verify the config and the Tactical RMM connection, then exit")
	flag.BoolVar(&initConfig, "init", false, "write an example config file and exit")
	flag.BoolVar(&force, "force", false, "overwrite an existing file when used with -init")
	flag.BoolVar(&showVersion, "version", false, "print the version and exit")
	flag.BoolVar(&standalone, "standalone", false, "run project and release tools without loading a Tactical RMM integration")
	flag.Parse()

	if showVersion {
		fmt.Println(version.String())
		return nil
	}
	if initConfig {
		path, err := config.Init(configPath, force)
		if err != nil {
			return err
		}
		fmt.Println("Wrote", path)
		fmt.Println("Set tactical.base_url and tactical.api_key, then start the server.")
		return nil
	}

	var (
		cfg  config.Config
		path string
		err  error
	)
	if standalone {
		if check {
			return fmt.Errorf("-check requires the Tactical RMM integration and cannot be used with -standalone")
		}
		if strings.TrimSpace(configPath) != "" {
			return fmt.Errorf("-config is not used with -standalone; transport settings come from environment variables")
		}
		cfg, err = config.Standalone()
		if err != nil {
			return err
		}
	} else {
		cfg, path, err = config.Load(configPath)
		if err != nil {
			if configPath == "" {
				return fmt.Errorf("%w\n\nCreate a config with: trmm-mcp -init", err)
			}
			return err
		}
	}
	// Command line flags win over file and environment values.
	if strings.TrimSpace(transport) != "" {
		cfg.Server.Transport = transport
	}
	if strings.TrimSpace(addr) != "" {
		cfg.Server.HTTPAddr = addr
	}
	if strings.TrimSpace(logLevel) != "" {
		cfg.Logging.Level = logLevel
	}
	if standalone {
		if err := cfg.ValidateServer(); err != nil {
			return err
		}
		cfg.Logging.Level = strings.ToLower(strings.TrimSpace(cfg.Logging.Level))
		switch cfg.Logging.Level {
		case "", "info":
			cfg.Logging.Level = "info"
		case "debug", "warn", "error":
		default:
			return fmt.Errorf("logging.level %q must be debug, info, warn or error", cfg.Logging.Level)
		}
	} else if err := cfg.Validate(); err != nil {
		return err
	}

	logger, closeLog, err := newLogger(cfg)
	if err != nil {
		return err
	}
	defer closeLog()

	if standalone {
		logger.Info("standalone mode: Tactical RMM configuration is not loaded")
	} else if path == "" {
		logger.Warn("no config file found, using environment variables and defaults")
	} else {
		logger.Info("loaded config", "path", path)
	}

	var api *trmm.Client
	if !standalone {
		api, err = trmm.New(trmm.Options{
			BaseURL:            cfg.Tactical.BaseURL,
			APIKey:             cfg.Tactical.APIKey,
			Timeout:            cfg.Tactical.Timeout.Duration(),
			InsecureSkipVerify: cfg.Tactical.InsecureSkipVerify,
			AllowInsecureHTTP:  cfg.Tactical.AllowInsecureHTTP,
			UserAgent:          "trmm-mcp/" + version.Version,
		})
		if err != nil {
			return err
		}
		if check {
			return runCheck(cfg, api)
		}
	}

	srv := server.New(cfg, api, logger)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if cfg.Server.Transport == "http" {
		return runHTTP(ctx, cfg, srv, logger)
	}

	if standalone {
		logger.Info("serving standalone project/release MCP over stdio")
	} else {
		logger.Info("serving MCP over stdio",
			"base_url", cfg.Tactical.BaseURL,
			"write_tools", cfg.Tactical.AllowWrite,
		)
	}
	if err := srv.Run(ctx, &mcp.StdioTransport{}); err != nil && !errors.Is(err, context.Canceled) {
		return err
	}
	return nil
}

func newLogger(cfg config.Config) (*slog.Logger, func(), error) {
	level := slog.LevelInfo
	switch cfg.Logging.Level {
	case "debug":
		level = slog.LevelDebug
	case "warn":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	}

	var out io.Writer = os.Stderr
	closer := func() {}
	if cfg.Logging.File != "" {
		f, err := os.OpenFile(cfg.Logging.File, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
		if err != nil {
			return nil, nil, fmt.Errorf("open log file %s: %w", cfg.Logging.File, err)
		}
		out = f
		closer = func() { _ = f.Close() }
	}
	return slog.New(slog.NewTextHandler(out, &slog.HandlerOptions{Level: level})), closer, nil
}

func runCheck(cfg config.Config, api *trmm.Client) error {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	fmt.Println("Base URL:", cfg.Tactical.BaseURL)
	fmt.Printf("API key: set (%d characters)\n", len(cfg.Tactical.APIKey))
	if cfg.Tactical.InsecureSkipVerify {
		fmt.Println("TLS verification: disabled")
	}
	if cfg.Tactical.AllowInsecureHTTP {
		fmt.Println("WARNING: Tactical API traffic, including the API key, is sent without TLS")
	}

	build, err := api.Ping(ctx)
	if err != nil {
		return fmt.Errorf("connection check failed: %w", err)
	}
	fmt.Println("Tactical RMM API:", build)

	raw, err := api.Get(ctx, "/agents/", nil)
	if err != nil {
		return fmt.Errorf("agent listing failed: %w", err)
	}
	var agents []struct {
		Hostname string `json:"hostname"`
		Status   string `json:"status"`
	}
	if err := json.Unmarshal(raw, &agents); err != nil {
		return fmt.Errorf("decode agents: %w", err)
	}
	online := 0
	for _, a := range agents {
		if strings.EqualFold(a.Status, "online") {
			online++
		}
	}
	fmt.Printf("Agents visible to this key: %d (online %d)\n", len(agents), online)
	fmt.Println("Write tools:", map[bool]string{true: "enabled", false: "disabled"}[cfg.Tactical.AllowWrite])
	fmt.Println("OK: configuration and authentication work.")
	return nil
}

func runHTTP(ctx context.Context, cfg config.Config, srv *mcp.Server, log *slog.Logger) error {
	listener, err := net.Listen("tcp", cfg.Server.HTTPAddr)
	if err != nil {
		return fmt.Errorf("listen for MCP HTTP on %s: %w", cfg.Server.HTTPAddr, err)
	}
	return serveHTTP(ctx, cfg, srv, log, listener)
}

func serveHTTP(ctx context.Context, cfg config.Config, srv *mcp.Server, log *slog.Logger, listener net.Listener) error {
	handler := mcp.NewStreamableHTTPHandler(
		func(*http.Request) *mcp.Server { return srv },
		&mcp.StreamableHTTPOptions{
			Stateless:    cfg.Server.Stateless,
			JSONResponse: cfg.Server.JSONResponse,
			Logger:       log,
		},
	)

	mux := http.NewServeMux()
	mux.Handle("/mcp", bearerAuth(cfg.Server.HTTPAuthToken, handler))
	mux.Handle("/mcp/", bearerAuth(cfg.Server.HTTPAuthToken, handler))
	// Health is intentionally public for liveness probes; MCP routes require a bearer token when configured.
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = io.WriteString(w, "ok\n")
	})

	httpSrv := &http.Server{
		Addr:              cfg.Server.HTTPAddr,
		Handler:           mux,
		ReadHeaderTimeout: 15 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Info("serving MCP over HTTP", "addr", listener.Addr().String(), "path", "/mcp", "write_tools", cfg.Tactical.AllowWrite, "http_auth", cfg.Server.HTTPAuthToken != "")
		errCh <- httpSrv.Serve(listener)
	}()

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		shutdownErr := httpSrv.Shutdown(shutdownCtx)
		cancel()
		if shutdownErr != nil {
			closeErr := httpSrv.Close()
			serveErr := <-errCh
			return errors.Join(
				fmt.Errorf("graceful HTTP shutdown failed: %w", shutdownErr),
				wrapHTTPServerError("force-close HTTP server", closeErr),
				wrapHTTPServerError("wait for HTTP server", serveErr),
			)
		}
		serveErr := <-errCh
		if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			return fmt.Errorf("HTTP server stopped after shutdown: %w", serveErr)
		}
		return nil
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return fmt.Errorf("MCP HTTP server stopped: %w", err)
	}
}

func wrapHTTPServerError(operation string, err error) error {
	if err == nil || errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return fmt.Errorf("%s: %w", operation, err)
}
