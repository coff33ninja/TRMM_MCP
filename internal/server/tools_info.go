package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"github.com/coff33ninja/trmm-mcp/internal/version"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type serverInfoInput struct{}

type apiGetInput struct {
	Path  string            `json:"path" jsonschema:"API path beginning with /, for example /automation/policies/ or /reporting/dataqueries/"`
	Query map[string]string `json:"query,omitempty" jsonschema:"optional query string parameters"`
	Limit int               `json:"limit,omitempty" jsonschema:"maximum characters of JSON to return (default 20000)"`
}

func (s *Server) registerInfoTools(srv *mcp.Server) {
	addReadTool(srv, "trmm_server_info",
		"Report the trmm-mcp build identity (version, commit, build time and dirty status) and summarise the Tactical RMM instance: version, base URL, and counts of clients, sites, agents (with online count) and scripts. Use this first to confirm the connection and identify the running MCP build.",
		s.toolServerInfo)
	addReadTool(srv, "trmm_api_get",
		"Escape hatch: GET any Tactical RMM API path and return the raw JSON. Use it for endpoints without a dedicated tool (for example /automation/policies/ or /reporting/dataqueries/). Read-only; paths must start with /. Some listings (alerts, audit log) use PATCH in Tactical and have dedicated tools instead.",
		s.toolAPIGet)
}

func (s *Server) toolServerInfo(ctx context.Context, _ *mcp.CallToolRequest, _ serverInfoInput) (*mcp.CallToolResult, any, error) {
	var b strings.Builder
	b.WriteString("MCP server: ")
	b.WriteString(version.String())
	b.WriteString("\n")
	b.WriteString("Base URL: ")
	b.WriteString(s.api.BaseURL())
	b.WriteString("\n")

	var notes []string
	raw, err := s.api.Get(ctx, "/core/dashinfo/", nil)
	if err != nil {
		return nil, nil, err
	}
	var dash map[string]any
	if err := json.Unmarshal(raw, &dash); err != nil {
		return nil, nil, fmt.Errorf("decode dashinfo: %w", err)
	}
	ver := digString(dash, "trmm_version")
	latest := digString(dash, "latest_trmm_ver")
	if ver == "" {
		ver = "unknown"
	}
	line := "Tactical RMM " + ver
	if latest != "" && latest != ver {
		line += " (latest available: " + latest + ")"
	}
	b.WriteString(line)
	b.WriteString("\n")

	clients, clientsErr := s.listClients(ctx)
	if clientsErr != nil {
		notes = append(notes, "clients: "+clientsErr.Error())
	}
	clientCount, siteCount := "unknown", "unknown"
	if clientsErr == nil {
		sites := 0
		for _, c := range clients {
			sites += len(c.Sites)
		}
		clientCount, siteCount = fmt.Sprint(len(clients)), fmt.Sprint(sites)
	}

	agents, agentsErr := s.decodeAgentList(ctx)
	if agentsErr != nil {
		notes = append(notes, "agents: "+agentsErr.Error())
	}
	online := 0
	maintenance := 0
	for _, a := range agents {
		if strings.EqualFold(a.Status, "online") {
			online++
		}
		if a.MaintenanceMode {
			maintenance++
		}
	}
	agentCount, onlineCount, maintenanceCount := "unknown", "unknown", "unknown"
	if agentsErr == nil {
		agentCount = fmt.Sprint(len(agents))
		onlineCount = fmt.Sprint(online)
		maintenanceCount = fmt.Sprint(maintenance)
	}

	scripts, scriptsErr := s.listScripts(ctx)
	if scriptsErr != nil {
		notes = append(notes, "scripts: "+scriptsErr.Error())
	}
	scriptCount := "unknown"
	if scriptsErr == nil {
		scriptCount = fmt.Sprint(len(scripts))
	}
	fmt.Fprintf(&b, "Clients: %s   Sites: %s   Agents: %s (online %s, maintenance %s)   Scripts: %s\n",
		clientCount, siteCount, agentCount, onlineCount, maintenanceCount, scriptCount)
	if s.cfg.Tactical.AllowWrite {
		b.WriteString("Write actions: enabled\n")
	} else {
		b.WriteString("Write actions: disabled (tactical.allow_write = false)\n")
	}
	for _, n := range notes {
		b.WriteString("warning: ")
		b.WriteString(n)
		b.WriteString("\n")
	}
	return s.respond(strings.TrimRight(b.String(), "\n"))
}

func (s *Server) toolAPIGet(ctx context.Context, _ *mcp.CallToolRequest, in apiGetInput) (*mcp.CallToolResult, any, error) {
	path := strings.TrimSpace(in.Path)
	if path == "" {
		return nil, nil, fmt.Errorf("path is required")
	}
	if strings.Contains(path, "://") {
		return nil, nil, fmt.Errorf("path must be a Tactical RMM API path such as /agents/, not a full URL")
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}

	q := url.Values{}
	for k, v := range in.Query {
		if strings.TrimSpace(k) != "" {
			q.Set(k, v)
		}
	}

	raw, err := s.api.Get(ctx, path, q)
	if err != nil {
		return nil, nil, err
	}
	limit := in.Limit
	if limit <= 0 {
		limit = 20000
	}
	if limit > s.cfg.Tactical.MaxOutputBytes {
		limit = s.cfg.Tactical.MaxOutputBytes
	}
	return s.respond(pretty(raw, limit))
}
