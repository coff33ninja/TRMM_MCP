// Package server registers the trmm-mcp tools on an MCP server.
package server

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/coff33ninja/trmm-mcp/internal/config"
	"github.com/coff33ninja/trmm-mcp/internal/releases"
	"github.com/coff33ninja/trmm-mcp/internal/trmm"
	"github.com/coff33ninja/trmm-mcp/internal/version"
)

const instructions = `You are connected to the independent Agent Systems Bridge MCP server (currently distributed as trmm-mcp). It is not affiliated with Tactical RMM.

Start with project_info to identify the product and current build. Use release_latest, release_history, release_notes and update_check to inspect upstream release information. These MCP tools are read-only and never install updates. The embedded trmm-mcp update CLI has explicitly approved activation for Windows portable EXE installs; MSI, DEB, RPM, PKG and Flatpak installations use their native installer or package manager.`

const tacticalInstructions = `The Tactical RMM API is an optional integration adapter. Read tools accept agent IDs or hostnames and may resolve a unique hostname substring. Every write requires the exact agent ID or exact hostname returned by live discovery; partial hostnames are rejected.

A reusable MCP prompt named tactical_rmm_guide is available for guided operations. Use it when the user requests Tactical RMM investigation or administration; its task, target and depth arguments are client-independent, although each AI client may present prompts differently. If the client does not expose MCP prompts, follow these server instructions and consult the handbook directly.

Before operational work, read trmm_handbook section=index and section=tool-map. When evaluating an API capability not yet exposed by this binary, also read section=upstream-api. This offline handbook explains the tools, API operations, permission boundaries, documented upstream capabilities, known adapter gaps and safe workflows. Then use trmm_server_info to identify the live Tactical instance and this trmm-mcp build. Discover targets with trmm_list_agents and inspect a selected target with trmm_get_agent. If a supported API operation fails with a possible contract issue, use trmm_api_compatibility to gather sanitized evidence before reporting drift. Prefer specific read tools over trmm_api_get. Never treat handbook examples or prior observations as live instance data.

The first-session write permission onboarding is mandatory. Read the write status from trmm_server_info and explain the difference between read-only inspection and state-changing management tools. If write tools are disabled, tell the user the connection is currently read-only and ask whether they want to enable write access or remain read-only. Never enable it silently, edit the server config or client registration, or restart the MCP process on the user's behalf. If the user chooses read-only while write tools are disabled, continue read-only. If write tools are already enabled and the user chooses read-only, explain that an administrator must set tactical.allow_write = false in the protected server config or set TRMM_ALLOW_WRITE=false in that MCP process environment, then restart/reconnect. If the user chooses write access, explain that an administrator must explicitly set tactical.allow_write = true in the protected server config or set TRMM_ALLOW_WRITE=true in the MCP process environment, then restart/reconnect. Do not claim write access is enabled until a refreshed connection and trmm_server_info confirm it. If the user declines or does not answer, remain read-only. If write tools are already enabled, disclose that fact; it is not blanket approval for any operation.

Write tools act on real machines: commands and scripts execute code, reboots can disconnect users, and service actions can stop production services. Each write requires a separate MCP elicitation response bound to the exact tool arguments and operation. The connected client should present this request for user approval; declined, cancelled, altered, expired or unsupported confirmations stop before the Tactical mutation. Write-tool availability is not blanket approval. Every write is recorded in Tactical's audit log under the API-key owner.`

// Server holds the shared dependencies for the tool handlers.
type Server struct {
	cfg           config.Config
	api           *trmm.Client
	log           *slog.Logger
	releaseClient *releases.Client
	confirmation  writeConfirmation
}

// New builds the MCP server and registers every enabled tool.
func New(cfg config.Config, api *trmm.Client, log *slog.Logger) *mcp.Server {
	releaseClient := releases.NewClient(releases.DefaultRepository, os.Getenv("TRMM_RELEASE_GITHUB_TOKEN"))
	return NewWithReleaseClient(cfg, api, log, releaseClient)
}

// NewWithReleaseClient constructs the MCP server with an injectable release
// client. The injection point keeps release lookups deterministic in tests.
func NewWithReleaseClient(cfg config.Config, api *trmm.Client, log *slog.Logger, releaseClient *releases.Client) *mcp.Server {
	s := &Server{
		cfg:           cfg,
		api:           api,
		log:           log,
		releaseClient: releaseClient,
		confirmation:  newWriteConfirmation(),
	}
	serverInstructions := instructions
	if api != nil {
		serverInstructions += "\n\n" + tacticalInstructions
	}
	srv := mcp.NewServer(
		&mcp.Implementation{
			Name:        "trmm-mcp",
			Title:       "Agent Systems Bridge",
			Description: "Independent agent-oriented systems bridge with modular API integrations",
			Version:     version.Version,
		},
		&mcp.ServerOptions{Instructions: serverInstructions, Logger: log},
	)

	s.registerReleaseTools(srv)
	if api != nil {
		s.registerInfoTools(srv)
		s.registerCompatibilityTools(srv)
		s.registerHandbookTools(srv)
		registerTacticalPrompts(srv)
		s.registerFleetTools(srv)
		s.registerAgentTools(srv)
		if cfg.Tactical.AllowWrite {
			s.registerActionTools(srv)
		}
	}
	return srv
}

// respond applies the configured output cap and returns a text result.
func (s *Server) respond(text string) (*mcp.CallToolResult, any, error) {
	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: truncate(text, s.cfg.Tactical.MaxOutputBytes)}},
	}, nil, nil
}

func (s *Server) limit(requested int) int {
	if requested <= 0 {
		return s.cfg.Tactical.DefaultLimit
	}
	if requested > config.MaxLimit {
		return config.MaxLimit
	}
	return requested
}

func addReadTool[In any](srv *mcp.Server, name, description string, h mcp.ToolHandlerFor[In, any]) {
	mcp.AddTool(srv, &mcp.Tool{
		Name:        name,
		Description: description,
		Annotations: &mcp.ToolAnnotations{
			ReadOnlyHint:  true,
			OpenWorldHint: boolPtr(false),
		},
	}, h)
}

func addWriteTool[In any](srv *mcp.Server, name, description string, idempotent, destructive bool, h mcp.ToolHandlerFor[In, any]) {
	mcp.AddTool(srv, &mcp.Tool{
		Name:        name,
		Description: description + " Every call requires explicit user confirmation; clients that cannot request confirmation are rejected.",
		Annotations: &mcp.ToolAnnotations{
			ReadOnlyHint:    false,
			IdempotentHint:  idempotent,
			DestructiveHint: boolPtr(destructive),
			OpenWorldHint:   boolPtr(false),
		},
	}, h)
}

func boolPtr(b bool) *bool { return &b }

// decodeAgentList fetches and decodes GET /agents/.
func (s *Server) decodeAgentList(ctx context.Context) ([]trmm.Agent, error) {
	raw, err := s.api.Get(ctx, "/agents/", nil)
	if err != nil {
		return nil, err
	}
	var agents []trmm.Agent
	if err := json.Unmarshal(raw, &agents); err != nil {
		return nil, fmt.Errorf("decode agent list: %w", err)
	}
	return agents, nil
}

// responseText turns a scalar JSON response into readable text.
func (s *Server) responseText(raw json.RawMessage) string {
	var str string
	if err := json.Unmarshal(raw, &str); err == nil {
		return str
	}
	return pretty(raw, s.cfg.Tactical.MaxOutputBytes)
}

// commandOutput renders the rawcmd / runscript result. Raw commands come back
// as a bare string of stdout; script runs as {stdout, stderr, retcode}.
func (s *Server) commandOutput(raw json.RawMessage) string {
	var stdoutOnly string
	if err := json.Unmarshal(raw, &stdoutOnly); err == nil {
		text := strings.TrimRight(stdoutOnly, "\n")
		if strings.TrimSpace(text) == "" {
			text = "(empty)"
		}
		return "--- stdout ---\n" + text +
			"\n\n(Tactical returned plain text for this run: no exit code or stderr.)"
	}

	var payload map[string]any
	if err := json.Unmarshal(raw, &payload); err != nil {
		return s.responseText(raw)
	}
	stdout := asString(payload["stdout"])
	stderr := asString(payload["stderr"])
	code, hasCode := payload["retcode"]
	elapsed := asString(payload["execution_time"])
	if stdout == "" && stderr == "" && !hasCode {
		return s.responseText(raw)
	}

	var b strings.Builder
	if hasCode {
		fmt.Fprintf(&b, "Exit code: %s", asString(code))
		if elapsed != "" {
			fmt.Fprintf(&b, "   Time: %ss", elapsed)
		}
		b.WriteString("\n")
	}
	b.WriteString("\n--- stdout ---\n")
	if strings.TrimSpace(stdout) == "" {
		b.WriteString("(empty)\n")
	} else {
		b.WriteString(strings.TrimRight(stdout, "\n"))
		b.WriteString("\n")
	}
	b.WriteString("\n--- stderr ---\n")
	if strings.TrimSpace(stderr) == "" {
		b.WriteString("(empty)\n")
	} else {
		b.WriteString(strings.TrimRight(stderr, "\n"))
		b.WriteString("\n")
	}
	return b.String()
}
