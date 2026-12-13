// Package server registers the trmm-mcp tools on an MCP server.
package server

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/coff33ninja/trmm-mcp/internal/config"
	"github.com/coff33ninja/trmm-mcp/internal/trmm"
	"github.com/coff33ninja/trmm-mcp/internal/version"
)

const instructions = `You are connected to a Tactical RMM instance through trmm-mcp.

Agent references: tools accept either the 43-character agent_id or the hostname.
If a hostname exists in more than one client/site the call fails and lists the
candidates; retry with the agent_id.

Start with trmm_server_info or trmm_list_agents. trmm_server_info also reports
the running trmm-mcp build version, commit, build time and dirty-tree state.
Prefer the specific read tools over trmm_api_get, which is an escape hatch for
endpoints that are not curated.

Write tools act on real machines: trmm_run_command and trmm_run_script execute
code, trmm_reboot_agent and trmm_install_updates can disconnect users, and
trmm_service_action can stop production services. Confirm the target and the
action with the user before running anything destructive or anything across
multiple agents. Every write is recorded in Tactical's audit log under the user
that owns the API key.`

// Server holds the shared dependencies for the tool handlers.
type Server struct {
	cfg config.Config
	api *trmm.Client
	log *slog.Logger
}

// New builds the MCP server and registers every enabled tool.
func New(cfg config.Config, api *trmm.Client, log *slog.Logger) *mcp.Server {
	s := &Server{cfg: cfg, api: api, log: log}
	srv := mcp.NewServer(
		&mcp.Implementation{
			Name:        "trmm-mcp",
			Title:       "Tactical RMM",
			Description: "Remote monitoring and management for Tactical RMM",
			Version:     version.Version,
		},
		&mcp.ServerOptions{Instructions: instructions, Logger: log},
	)

	s.registerInfoTools(srv)
	s.registerFleetTools(srv)
	s.registerAgentTools(srv)
	if cfg.Tactical.AllowWrite {
		s.registerActionTools(srv)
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
		Description: description,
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
