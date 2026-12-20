package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/coff33ninja/trmm-mcp/internal/config"
	"github.com/coff33ninja/trmm-mcp/internal/openai_compat"
	"github.com/coff33ninja/trmm-mcp/internal/server"
	"github.com/coff33ninja/trmm-mcp/internal/trmm"
	"github.com/coff33ninja/trmm-mcp/internal/version"
)

func runFunctions(args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		printFunctionsHelp(stdout)
		return nil
	}

	command := args[0]
	flags := flag.NewFlagSet("functions "+command, flag.ContinueOnError)
	flags.SetOutput(stderr)
	configPath := flags.String("config", "", "path to trmm-mcp.toml")
	standalone := flags.Bool("standalone", false, "use project/release tools without Tactical RMM configuration")
	format := flags.String("format", "chat-completions", "tool format: chat-completions or responses")
	name := flags.String("name", "", "function name to execute")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected arguments: %s", strings.Join(flags.Args(), " "))
	}
	if *standalone && *configPath != "" {
		return errors.New("--config cannot be used with --standalone")
	}

	switch command {
	case "tools":
		if *format != "chat-completions" && *format != "responses" {
			return fmt.Errorf("unsupported function format %q (use chat-completions or responses)", *format)
		}
	case "call":
		if strings.TrimSpace(*name) == "" {
			return errors.New("--name is required for functions call")
		}
	default:
		return fmt.Errorf("unknown functions command %q (use tools or call)", command)
	}

	cfg, api, logger, closeLog, err := loadFunctionRuntime(*configPath, *standalone)
	if err != nil {
		return err
	}
	defer closeLog()

	ctx := context.Background()
	input := bufio.NewReader(stdin)
	mcpServer := server.New(cfg, api, logger)
	var approve openai_compat.ApprovalHandler
	if api != nil && cfg.Tactical.AllowWrite {
		approve = terminalApproval(input, stderr)
	}
	bridge, err := openai_compat.New(ctx, mcpServer, approve)
	if err != nil {
		return err
	}
	defer bridge.Close()

	switch command {
	case "tools":
		encoder := json.NewEncoder(stdout)
		encoder.SetIndent("", "  ")
		if *format == "responses" {
			return encoder.Encode(bridge.ResponsesTools())
		}
		return encoder.Encode(bridge.Tools())
	case "call":
		line, err := input.ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return fmt.Errorf("read function arguments: %w", err)
		}
		line = strings.TrimSpace(line)
		if line == "" {
			return errors.New("provide one JSON object line on stdin containing the function arguments")
		}
		result, err := bridge.Call(ctx, *name, json.RawMessage(line))
		if err != nil {
			return err
		}
		encoder := json.NewEncoder(stdout)
		return encoder.Encode(result)
	default:
		return fmt.Errorf("unknown functions command %q", command)
	}
}

func loadFunctionRuntime(configPath string, standalone bool) (config.Config, *trmm.Client, *slog.Logger, func(), error) {
	var (
		cfg config.Config
		api *trmm.Client
		err error
	)
	if standalone {
		cfg, err = config.Standalone()
		if err == nil {
			err = cfg.ValidateServer()
		}
	} else {
		cfg, _, err = config.Load(configPath)
		if err == nil {
			err = cfg.Validate()
		}
		if err == nil {
			api, err = trmm.New(trmm.Options{
				BaseURL:            cfg.Tactical.BaseURL,
				APIKey:             cfg.Tactical.APIKey,
				Timeout:            cfg.Tactical.Timeout.Duration(),
				InsecureSkipVerify: cfg.Tactical.InsecureSkipVerify,
				AllowInsecureHTTP:  cfg.Tactical.AllowInsecureHTTP,
				UserAgent:          "trmm-mcp/" + version.Version,
			})
		}
	}
	if err != nil {
		return config.Config{}, nil, nil, nil, err
	}
	logger, closeLog, err := newLogger(cfg)
	if err != nil {
		return config.Config{}, nil, nil, nil, err
	}
	return cfg, api, logger, closeLog, nil
}

func terminalApproval(reader *bufio.Reader, stderr io.Writer) openai_compat.ApprovalHandler {
	return func(_ context.Context, request *mcp.ElicitRequest) (*mcp.ElicitResult, error) {
		if request == nil || request.Params == nil {
			return nil, errors.New("invalid approval request; operation was not approved")
		}
		if request.Params.Mode != "form" {
			return nil, fmt.Errorf("unsupported approval mode %q; operation was not approved", request.Params.Mode)
		}
		_, _ = fmt.Fprintln(stderr, "\nUSER APPROVAL REQUIRED")
		_, _ = fmt.Fprintln(stderr, request.Params.Message)
		if request.Params.RequestedSchema != nil {
			if schema, err := json.MarshalIndent(request.Params.RequestedSchema, "", "  "); err == nil {
				_, _ = fmt.Fprintln(stderr, "Requested confirmation:", string(schema))
			}
		}
		_, _ = fmt.Fprint(stderr, "Type 'approve' to authorize this exact operation, or anything else to decline: ")
		answer, err := reader.ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("read approval response: %w", err)
		}
		if strings.TrimSpace(answer) != "approve" {
			return &mcp.ElicitResult{Action: "decline"}, nil
		}
		return &mcp.ElicitResult{
			Action:  "accept",
			Content: map[string]any{"approved": true},
		}, nil
	}
}

func printFunctionsHelp(w io.Writer) {
	_, _ = fmt.Fprintln(w, "OpenAI-compatible function tools backed by the native MCP server.\n\nUsage:\n  trmm-mcp functions tools [--format chat-completions|responses] [--config PATH|--standalone]\n  trmm-mcp functions call --name FUNCTION [--config PATH] [--standalone] < arguments.jsonl\n\nCommands:\n  tools   Print the registered function definitions as JSON.\n  call    Execute one function. Supply its JSON arguments as one line on stdin.\n\nSafety:\n  Read-only functions are available by default.\n  Write functions are available only when tactical.allow_write is enabled in the\n  protected server configuration. Each write still requires a separate local\n  approval: type 'approve' at the terminal prompt. Non-interactive calls fail\n  closed when approval cannot be obtained.\n\nThe command writes machine-readable JSON to stdout and diagnostics/approval\nprompts to stderr. It does not start an HTTP listener or contact a model provider.")
}
