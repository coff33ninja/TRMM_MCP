package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/coff33ninja/trmm-mcp/internal/trmm"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type listAgentsInput struct {
	Client         string `json:"client,omitempty" jsonschema:"case-insensitive match on the client name"`
	Site           string `json:"site,omitempty" jsonschema:"case-insensitive match on the site name"`
	MonitoringType string `json:"monitoring_type,omitempty" jsonschema:"filter by server or workstation"`
	Status         string `json:"status,omitempty" jsonschema:"filter by status: online, offline or overdue"`
	Search         string `json:"search,omitempty" jsonschema:"match hostname, description, logged-in user or OS"`
	Limit          int    `json:"limit,omitempty" jsonschema:"maximum agents to return (default 40, max 500)"`
}

type getAgentInput struct {
	Agent   string `json:"agent" jsonschema:"agent_id or hostname"`
	Verbose bool   `json:"verbose,omitempty" jsonschema:"append the full agent JSON (services and WMI detail removed)"`
}

type agentChecksInput struct {
	Agent  string `json:"agent" jsonschema:"agent_id or hostname"`
	Status string `json:"status,omitempty" jsonschema:"filter by result status: passing, failing, warning or pending"`
	Limit  int    `json:"limit,omitempty" jsonschema:"maximum checks to return (default 40, max 500)"`
}

type agentHistoryInput struct {
	Agent string `json:"agent" jsonschema:"agent_id or hostname"`
	Limit int    `json:"limit,omitempty" jsonschema:"number of history entries (default 25, max 200)"`
}

type agentProcessesInput struct {
	Agent  string `json:"agent" jsonschema:"agent_id or hostname"`
	Search string `json:"search,omitempty" jsonschema:"case-insensitive match on process name"`
	Sort   string `json:"sort,omitempty" jsonschema:"mem (default), cpu, name or pid"`
	Limit  int    `json:"limit,omitempty" jsonschema:"maximum processes to return (default 30, max 500)"`
}

type agentServicesInput struct {
	Agent  string `json:"agent" jsonschema:"agent_id or hostname"`
	Search string `json:"search,omitempty" jsonschema:"case-insensitive match on service name or display name"`
	Status string `json:"status,omitempty" jsonschema:"filter by status: running, stopped or paused"`
	Limit  int    `json:"limit,omitempty" jsonschema:"maximum services to return (default 50, max 500)"`
}

type agentSoftwareInput struct {
	Agent  string `json:"agent" jsonschema:"agent_id or hostname"`
	Search string `json:"search,omitempty" jsonschema:"case-insensitive match on name, publisher or version"`
	Limit  int    `json:"limit,omitempty" jsonschema:"maximum titles to return (default 50, max 500)"`
}

type agentUpdatesInput struct {
	Agent  string `json:"agent" jsonschema:"agent_id or hostname"`
	All    bool   `json:"all,omitempty" jsonschema:"include installed updates (default only shows pending updates)"`
	Search string `json:"search,omitempty" jsonschema:"case-insensitive match on KB number or title"`
	Limit  int    `json:"limit,omitempty" jsonschema:"maximum updates to return (default 50, max 500)"`
}

type agentEventLogInput struct {
	Agent string `json:"agent" jsonschema:"agent_id or hostname"`
	Log   string `json:"log,omitempty" jsonschema:"System (default), Application or Security"`
	Days  int    `json:"days,omitempty" jsonschema:"how many days back to read (default 1, max 30)"`
	Limit int    `json:"limit,omitempty" jsonschema:"number of recent events to render (default 20, max 200)"`
}

func (s *Server) registerAgentTools(srv *mcp.Server) {
	addReadTool(srv, "trmm_list_agents",
		"List managed agents with status, client, site, OS, last seen, failing checks and pending actions. Filter by client, site, status, monitoring type or a hostname search.",
		s.toolListAgents)
	addReadTool(srv, "trmm_get_agent",
		"Get one agent's details: hardware, disks, IPs, OS, uptime, checks, pending actions and policy summary.",
		s.toolGetAgent)
	addReadTool(srv, "trmm_agent_checks",
		"List the checks assigned to an agent with their latest result status.",
		s.toolAgentChecks)
	addReadTool(srv, "trmm_agent_history",
		"Recent command, script and task run history for an agent, newest first.",
		s.toolAgentHistory)
	addReadTool(srv, "trmm_agent_processes",
		"List processes on an agent, top memory consumers first by default. This contacts the agent live.",
		s.toolAgentProcesses)
	addReadTool(srv, "trmm_agent_services",
		"List Windows services on an agent with state and start type. This contacts the agent live.",
		s.toolAgentServices)
	addReadTool(srv, "trmm_agent_software",
		"Search the installed software inventory of an agent.",
		s.toolAgentSoftware)
	addReadTool(srv, "trmm_agent_updates",
		"List Windows updates for an agent with install state and approval action; pending updates by default.",
		s.toolAgentUpdates)
	addReadTool(srv, "trmm_agent_eventlog",
		"Read an agent's Windows event log for the last N days. Returns level/source counts plus the most recent entries. System/Application are fast; Security can take minutes.",
		s.toolAgentEventLog)
}

func (s *Server) toolListAgents(ctx context.Context, _ *mcp.CallToolRequest, in listAgentsInput) (*mcp.CallToolResult, any, error) {
	agents, err := s.decodeAgentList(ctx)
	if err != nil {
		return nil, nil, err
	}

	clientNeedle := strings.ToLower(strings.TrimSpace(in.Client))
	siteNeedle := strings.ToLower(strings.TrimSpace(in.Site))
	monitoring := strings.ToLower(strings.TrimSpace(in.MonitoringType))
	status := strings.ToLower(strings.TrimSpace(in.Status))
	search := strings.ToLower(strings.TrimSpace(in.Search))

	filtered := agents[:0]
	for _, a := range agents {
		if clientNeedle != "" && !strings.Contains(strings.ToLower(a.ClientName), clientNeedle) {
			continue
		}
		if siteNeedle != "" && !strings.Contains(strings.ToLower(a.SiteName), siteNeedle) {
			continue
		}
		if monitoring != "" && !strings.EqualFold(a.MonitoringType, monitoring) {
			continue
		}
		if status != "" && !strings.EqualFold(a.Status, status) {
			continue
		}
		if search != "" {
			haystack := strings.ToLower(strings.Join([]string{
				a.Hostname, a.Description, a.LoggedUsername, a.ClientName, a.SiteName, a.OperatingSystem,
			}, " "))
			if !strings.Contains(haystack, search) {
				continue
			}
		}
		filtered = append(filtered, a)
	}
	sort.Slice(filtered, func(i, j int) bool {
		return strings.ToLower(filtered[i].Hostname) < strings.ToLower(filtered[j].Hostname)
	})

	limit := s.limit(in.Limit)
	rows := make([][]string, 0, min(limit, len(filtered)))
	for i, a := range filtered {
		if i == limit {
			break
		}
		rows = append(rows, []string{
			a.Hostname,
			strings.ToUpper(dash(a.Status)),
			dash(a.MonitoringType),
			dash(a.ClientName),
			dash(a.SiteName),
			clip(dash(a.OperatingSystem), 34),
			clip(dash(a.LastSeen), 19),
			checkCell(a.Checks),
			fmt.Sprint(a.PendingActionsCount),
			flagCell(a.MaintenanceMode, "maint"),
			a.AgentID,
		})
	}
	out := fmt.Sprintf("Agents: %d of %d shown\n\n", len(rows), len(filtered))
	out += table([]string{"HOSTNAME", "STATUS", "TYPE", "CLIENT", "SITE", "OS", "LAST SEEN", "CHECKS", "PEND", "FLAGS", "AGENT_ID"}, rows)
	if note := listNote(len(rows), len(filtered)); note != "" {
		out += "\n\n" + note
	}
	return s.respond(out)
}

func (s *Server) toolGetAgent(ctx context.Context, _ *mcp.CallToolRequest, in getAgentInput) (*mcp.CallToolResult, any, error) {
	ref, err := s.resolveAgent(ctx, in.Agent)
	if err != nil {
		return nil, nil, err
	}
	raw, err := s.api.Get(ctx, fmt.Sprintf("/agents/%s/", url.PathEscape(ref.ID)), nil)
	if err != nil {
		return nil, nil, err
	}
	var agent map[string]any
	if err := json.Unmarshal(raw, &agent); err != nil {
		return nil, nil, fmt.Errorf("decode agent: %w", err)
	}

	checks := ""
	if m, ok := agent["checks"].(map[string]any); ok {
		checks = checksSummary(m)
	}

	shell := digString(agent, "effective_default_shell")
	if shell == "" || shell == "use_global" {
		shell = digString(agent, "default_shell")
	}
	if shell == "use_global" {
		shell = ""
	}
	loggedIn := digString(agent, "logged_in_username")
	lastLoggedIn := digString(agent, "last_logged_in_user")
	if strings.EqualFold(loggedIn, lastLoggedIn) {
		lastLoggedIn = ""
	}

	pairs := [][2]string{
		{"Hostname", digString(agent, "hostname")},
		{"Agent ID", digString(agent, "agent_id")},
		{"Status", strings.ToUpper(digString(agent, "status"))},
		{"Client / site", joinNonEmpty(" / ", digString(agent, "client"), digString(agent, "site_name"))},
		{"Type", digString(agent, "monitoring_type")},
		{"Platform", joinNonEmpty(" ", digString(agent, "operating_system"), "("+digString(agent, "plat")+"/"+digString(agent, "goarch")+")")},
		{"Agent version", digString(agent, "version")},
		{"CPU", digString(agent, "cpu_model")},
		{"RAM", digString(agent, "total_ram") + " GB"},
		{"Disks", disksSummary(agent["disks"])},
		{"Local IPs", digString(agent, "local_ips")},
		{"Public IP", digString(agent, "public_ip")},
		{"Logged in", loggedIn},
		{"Last logged in", lastLoggedIn},
		{"Last seen", digString(agent, "last_seen")},
		{"Uptime", uptime(dig(agent, "boot_time"))},
		{"Default shell", shell},
		{"Checks", checks},
		{"Pending actions", asString(agent["pending_actions_count"])},
		{"Needs reboot", fmt.Sprint(asBool(agent["needs_reboot"]))},
		{"Maintenance", fmt.Sprint(asBool(agent["maintenance_mode"]))},
		{"Mesh node", digString(agent, "mesh_node_id")},
		{"Description", digString(agent, "description")},
	}

	kept := make([][2]string, 0, len(pairs))
	for _, p := range pairs {
		if strings.TrimSpace(p[1]) != "" && strings.TrimSpace(p[1]) != " GB" {
			kept = append(kept, p)
		}
	}
	out := kv(kept)

	if in.Verbose {
		delete(agent, "services")
		delete(agent, "wmi_detail")
		delete(agent, "all_timezones")
		delete(agent, "winupdatepolicy")
		delete(agent, "effective_patch_policy")
		out += "\n\n--- raw agent ---\n" + pretty(agent, s.cfg.Tactical.MaxOutputBytes)
	}
	return s.respond(out)
}

func (s *Server) toolAgentChecks(ctx context.Context, _ *mcp.CallToolRequest, in agentChecksInput) (*mcp.CallToolResult, any, error) {
	ref, err := s.resolveAgent(ctx, in.Agent)
	if err != nil {
		return nil, nil, err
	}
	raw, err := s.api.Get(ctx, fmt.Sprintf("/agents/%s/checks/", url.PathEscape(ref.ID)), nil)
	if err != nil {
		return nil, nil, err
	}
	var checks []map[string]any
	if err := json.Unmarshal(raw, &checks); err != nil {
		return nil, nil, fmt.Errorf("decode checks: %w", err)
	}

	filter := strings.ToLower(strings.TrimSpace(in.Status))
	type row struct {
		status string
		cells  []string
	}
	collected := make([]row, 0, len(checks))
	for _, c := range checks {
		status := strings.ToLower(digString(c, "check_result", "status"))
		if status == "" {
			status = "pending"
		}
		if filter != "" && status != filter {
			continue
		}
		name := digString(c, "readable_desc")
		if name == "" {
			name = digString(c, "name")
		}
		detail := digString(c, "check_result", "more_info")
		if detail == "" {
			detail = digString(c, "check_result", "error")
		}
		collected = append(collected, row{
			status: status,
			cells: []string{
				strings.ToUpper(status),
				clip(dash(name), 55),
				dash(digString(c, "check_type")),
				clip(dash(digString(c, "check_result", "last_run")), 24),
				clip(detail, 70),
			},
		})
	}

	priority := map[string]int{"failing": 0, "warning": 1, "pending": 2, "passing": 3}
	sort.SliceStable(collected, func(i, j int) bool {
		if priority[collected[i].status] == priority[collected[j].status] {
			return collected[i].cells[1] < collected[j].cells[1]
		}
		return priority[collected[i].status] < priority[collected[j].status]
	})

	limit := s.limit(in.Limit)
	rows := make([][]string, 0, min(limit, len(collected)))
	for i, r := range collected {
		if i == limit {
			break
		}
		rows = append(rows, r.cells)
	}
	out := fmt.Sprintf("Checks on %s: %d shown of %d\n\n", ref.label(), len(rows), len(collected))
	out += table([]string{"STATUS", "CHECK", "TYPE", "LAST RUN", "DETAIL"}, rows)
	if len(rows) == 0 {
		out += "\nNo checks configured on this agent."
	}
	return s.respond(out)
}

func (s *Server) toolAgentHistory(ctx context.Context, _ *mcp.CallToolRequest, in agentHistoryInput) (*mcp.CallToolResult, any, error) {
	ref, err := s.resolveAgent(ctx, in.Agent)
	if err != nil {
		return nil, nil, err
	}
	limit := s.limit(in.Limit)
	if limit > 200 {
		limit = 200
	}
	q := url.Values{}
	q.Set("page_size", fmt.Sprint(limit))
	q.Set("ordering", "-time")
	raw, err := s.api.Get(ctx, fmt.Sprintf("/agents/v2/%s/history/", url.PathEscape(ref.ID)), q)
	if err != nil {
		return nil, nil, err
	}

	var page struct {
		Count   int              `json:"count"`
		Results []map[string]any `json:"results"`
	}
	entries := []map[string]any(nil)
	if err := json.Unmarshal(raw, &page); err == nil && page.Results != nil {
		entries = page.Results
	} else if err := json.Unmarshal(raw, &entries); err != nil {
		return nil, nil, fmt.Errorf("decode history: %w", err)
	}

	rows := make([][]string, 0, len(entries))
	for _, entry := range entries {
		detail := digString(entry, "command")
		if detail == "" {
			detail = digString(entry, "script_name")
		}
		if detail == "" {
			detail = "script " + digString(entry, "script")
		}
		if stdout := digString(entry, "script_results", "stdout"); stdout != "" {
			detail += " -> " + clip(stdout, 60)
		}
		rows = append(rows, []string{
			clip(dash(digString(entry, "time")), 24),
			dash(digString(entry, "type")),
			clip(dash(digString(entry, "username")), 20),
			clip(detail, 100),
		})
	}
	out := fmt.Sprintf("History for %s: %d entries\n\n", ref.label(), len(rows))
	out += table([]string{"TIME", "TYPE", "USER", "DETAIL"}, rows)
	return s.respond(out)
}

func (s *Server) toolAgentProcesses(ctx context.Context, _ *mcp.CallToolRequest, in agentProcessesInput) (*mcp.CallToolResult, any, error) {
	ref, err := s.resolveAgent(ctx, in.Agent)
	if err != nil {
		return nil, nil, err
	}
	raw, err := s.api.Get(ctx, fmt.Sprintf("/agents/%s/processes/", url.PathEscape(ref.ID)), nil)
	if err != nil {
		return nil, nil, err
	}
	var processes []trmm.Process
	if err := json.Unmarshal(raw, &processes); err != nil {
		return nil, nil, fmt.Errorf("decode processes: %w", err)
	}

	needle := strings.ToLower(strings.TrimSpace(in.Search))
	filtered := processes[:0]
	var totalBytes int64
	for _, p := range processes {
		if needle != "" && !strings.Contains(strings.ToLower(p.Name), needle) {
			continue
		}
		filtered = append(filtered, p)
		totalBytes += p.MemBytes
	}

	switch strings.ToLower(strings.TrimSpace(in.Sort)) {
	case "cpu":
		sort.Slice(filtered, func(i, j int) bool { return filtered[i].CPUPercent > filtered[j].CPUPercent })
	case "name":
		sort.Slice(filtered, func(i, j int) bool {
			return strings.ToLower(filtered[i].Name) < strings.ToLower(filtered[j].Name)
		})
	case "pid":
		sort.Slice(filtered, func(i, j int) bool { return filtered[i].PID < filtered[j].PID })
	default:
		sort.Slice(filtered, func(i, j int) bool { return filtered[i].MemBytes > filtered[j].MemBytes })
	}

	limit := s.limit(in.Limit)
	rows := make([][]string, 0, min(limit, len(filtered)))
	for i, p := range filtered {
		if i == limit {
			break
		}
		rows = append(rows, []string{
			fmt.Sprint(p.PID), clip(p.Name, 40), clip(p.Username, 30),
			humanBytes(p.MemBytes), fmt.Sprintf("%.1f%%", p.CPUPercent.Float64()),
		})
	}
	out := fmt.Sprintf("Processes on %s: %d shown of %d   (total RAM held by matched processes: %s)\n\n",
		ref.label(), len(rows), len(filtered), humanBytes(totalBytes))
	out += table([]string{"PID", "NAME", "USER", "MEMORY", "CPU"}, rows)
	return s.respond(out)
}

func (s *Server) toolAgentServices(ctx context.Context, _ *mcp.CallToolRequest, in agentServicesInput) (*mcp.CallToolResult, any, error) {
	ref, err := s.resolveAgent(ctx, in.Agent)
	if err != nil {
		return nil, nil, err
	}
	// This endpoint asks the agent for live data, so a long deadline helps on slow links.
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	raw, err := s.api.Get(ctx, fmt.Sprintf("/services/%s/", url.PathEscape(ref.ID)), nil)
	if err != nil {
		return nil, nil, err
	}
	var services []trmm.Service
	if err := json.Unmarshal(raw, &services); err != nil {
		return nil, nil, fmt.Errorf("decode services: %w", err)
	}

	needle := strings.ToLower(strings.TrimSpace(in.Search))
	status := strings.ToLower(strings.TrimSpace(in.Status))
	running := 0
	filtered := services[:0]
	for _, svc := range services {
		if needle != "" {
			haystack := strings.ToLower(svc.Name + " " + svc.DisplayName)
			if !strings.Contains(haystack, needle) {
				continue
			}
		}
		if status != "" && !strings.EqualFold(svc.Status, status) {
			continue
		}
		if strings.EqualFold(svc.Status, "running") {
			running++
		}
		filtered = append(filtered, svc)
	}
	sort.Slice(filtered, func(i, j int) bool {
		return strings.ToLower(filtered[i].Name) < strings.ToLower(filtered[j].Name)
	})

	limit := s.limit(in.Limit)
	rows := make([][]string, 0, min(limit, len(filtered)))
	for i, svc := range filtered {
		if i == limit {
			break
		}
		rows = append(rows, []string{
			clip(svc.Name, 32), dash(svc.Status), dash(svc.StartType),
			clip(dash(svc.Username), 22), clip(dash(svc.DisplayName), 48),
		})
	}
	out := fmt.Sprintf("Services on %s: %d shown of %d (%d running)\n\n", ref.label(), len(rows), len(filtered), running)
	out += table([]string{"NAME", "STATUS", "START", "USER", "DISPLAY NAME"}, rows)
	if note := listNote(len(rows), len(filtered)); note != "" {
		out += "\n\n" + note
	}
	return s.respond(out)
}

func (s *Server) toolAgentSoftware(ctx context.Context, _ *mcp.CallToolRequest, in agentSoftwareInput) (*mcp.CallToolResult, any, error) {
	ref, err := s.resolveAgent(ctx, in.Agent)
	if err != nil {
		return nil, nil, err
	}
	raw, err := s.api.Get(ctx, fmt.Sprintf("/software/%s/", url.PathEscape(ref.ID)), nil)
	if err != nil {
		return nil, nil, err
	}
	var inventory trmm.SoftwareInventory
	if err := json.Unmarshal(raw, &inventory); err != nil {
		return nil, nil, fmt.Errorf("decode software: %w", err)
	}

	needle := strings.ToLower(strings.TrimSpace(in.Search))
	filtered := inventory.Software[:0]
	for _, sw := range inventory.Software {
		if needle != "" {
			haystack := strings.ToLower(sw.Name + " " + sw.Publisher + " " + sw.Version)
			if !strings.Contains(haystack, needle) {
				continue
			}
		}
		filtered = append(filtered, sw)
	}
	sort.Slice(filtered, func(i, j int) bool {
		return strings.ToLower(filtered[i].Name) < strings.ToLower(filtered[j].Name)
	})

	limit := s.limit(in.Limit)
	rows := make([][]string, 0, min(limit, len(filtered)))
	for i, sw := range filtered {
		if i == limit {
			break
		}
		rows = append(rows, []string{
			clip(sw.Name, 55), clip(dash(sw.Version), 18), clip(dash(sw.Publisher), 34), dash(sw.Size),
		})
	}
	out := fmt.Sprintf("Software on %s: %d shown of %d titles\n\n", ref.label(), len(rows), len(filtered))
	out += table([]string{"NAME", "VERSION", "PUBLISHER", "SIZE"}, rows)
	if note := listNote(len(rows), len(filtered)); note != "" {
		out += "\n\n" + note
	}
	return s.respond(out)
}

func (s *Server) toolAgentUpdates(ctx context.Context, _ *mcp.CallToolRequest, in agentUpdatesInput) (*mcp.CallToolResult, any, error) {
	ref, err := s.resolveAgent(ctx, in.Agent)
	if err != nil {
		return nil, nil, err
	}
	raw, err := s.api.Get(ctx, fmt.Sprintf("/winupdate/%s/", url.PathEscape(ref.ID)), nil)
	if err != nil {
		return nil, nil, err
	}
	var updates []trmm.WinUpdate
	if err := json.Unmarshal(raw, &updates); err != nil {
		return nil, nil, fmt.Errorf("decode updates: %w", err)
	}

	needle := strings.ToLower(strings.TrimSpace(in.Search))
	pending, installed, approved := 0, 0, 0
	filtered := updates[:0]
	for _, u := range updates {
		if u.Installed {
			installed++
		} else {
			pending++
		}
		if strings.ToLower(u.Action) != "nothing" && u.Action != "" {
			approved++
		}
		if !in.All && u.Installed {
			continue
		}
		if needle != "" && !strings.Contains(strings.ToLower(u.KB+" "+u.Title), needle) {
			continue
		}
		filtered = append(filtered, u)
	}

	limit := s.limit(in.Limit)
	rows := make([][]string, 0, min(limit, len(filtered)))
	for i, u := range filtered {
		if i == limit {
			break
		}
		rows = append(rows, []string{
			dash(u.KB), clip(u.Title, 70), boolCell(u.Installed), dash(u.Action), dash(u.Result), dash(u.Severity),
		})
	}
	out := fmt.Sprintf("Windows updates on %s: %d pending, %d installed, %d with an action set\n\n",
		ref.label(), pending, installed, approved)
	out += table([]string{"KB", "TITLE", "INSTALLED", "ACTION", "RESULT", "SEVERITY"}, rows)
	if note := listNote(len(rows), len(filtered)); note != "" {
		out += "\n\n" + note
	}
	return s.respond(out)
}

func (s *Server) toolAgentEventLog(ctx context.Context, _ *mcp.CallToolRequest, in agentEventLogInput) (*mcp.CallToolResult, any, error) {
	ref, err := s.resolveAgent(ctx, in.Agent)
	if err != nil {
		return nil, nil, err
	}
	logName := strings.TrimSpace(in.Log)
	if logName == "" {
		logName = "System"
	}
	switch strings.ToLower(logName) {
	case "system":
		logName = "System"
	case "application":
		logName = "Application"
	case "security":
		logName = "Security"
	default:
		return nil, nil, fmt.Errorf("log must be System, Application or Security")
	}
	days := in.Days
	if days <= 0 {
		days = 1
	}
	if days > 30 {
		days = 30
	}
	limit := in.Limit
	if limit <= 0 {
		limit = 20
	}
	if limit > 200 {
		limit = 200
	}

	// Security logs are slow to read on the agent; give them room.
	timeout := 60 * time.Second
	if logName == "Security" {
		timeout = 4 * time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	raw, err := s.api.Get(ctx, fmt.Sprintf("/agents/%s/eventlog/%s/%d/", url.PathEscape(ref.ID), logName, days), nil)
	if err != nil {
		return nil, nil, err
	}
	var entries []trmm.EventLogEntry
	if err := json.Unmarshal(raw, &entries); err != nil {
		return nil, nil, fmt.Errorf("decode event log: %w", err)
	}

	levels := map[string]int{}
	sources := map[string]int{}
	for _, e := range entries {
		levels[strings.ToUpper(dash(e.EventType))]++
		sources[dash(e.Source)]++
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Time > entries[j].Time })

	rows := make([][]string, 0, min(limit, len(entries)))
	for i, e := range entries {
		if i == limit {
			break
		}
		rows = append(rows, []string{
			clip(e.Time, 30), strings.ToUpper(dash(e.EventType)), clip(dash(e.Source), 24),
			fmt.Sprint(e.EventID), clip(e.Message, 110),
		})
	}

	var b strings.Builder
	fmt.Fprintf(&b, "%s log on %s, last %d day(s): %d events\n", logName, ref.label(), days, len(entries))
	b.WriteString("Levels: ")
	levelParts := make([]string, 0, len(levels))
	for _, k := range sortedKeys(levels) {
		levelParts = append(levelParts, fmt.Sprintf("%s=%d", k, levels[k]))
	}
	b.WriteString(strings.Join(levelParts, ", "))
	b.WriteString("\n")
	b.WriteString("Top sources: ")
	sourceKeys := sortedKeys(sources)
	if len(sourceKeys) > 5 {
		sourceKeys = sourceKeys[:5]
	}
	sourceParts := make([]string, 0, len(sourceKeys))
	for _, k := range sourceKeys {
		sourceParts = append(sourceParts, fmt.Sprintf("%s=%d", k, sources[k]))
	}
	b.WriteString(strings.Join(sourceParts, ", "))
	b.WriteString("\n\n")
	b.WriteString(table([]string{"TIME", "LEVEL", "SOURCE", "ID", "MESSAGE"}, rows))
	if note := listNote(len(rows), len(entries)); note != "" {
		b.WriteString("\n\n")
		b.WriteString(note)
	}
	return s.respond(b.String())
}

// checksSummary renders the check rollup without printing empty fields.
func checksSummary(m map[string]any) string {
	total := asString(m["total"])
	if total == "" {
		return ""
	}
	parts := []string{total + " total"}
	for _, key := range []string{"failing", "warning", "passing"} {
		if v := asString(m[key]); v != "" && v != "0" {
			parts = append(parts, v+" "+key)
		}
	}
	if asBool(m["has_failing_checks"]) {
		parts = append(parts, "action needed")
	}
	return strings.Join(parts, ", ")
}

func checkCell(c trmm.CheckSummary) string {
	if c.Total == 0 {
		return "none"
	}
	if c.Failing > 0 {
		return fmt.Sprintf("%d failing", c.Failing)
	}
	return "ok"
}

func flagCell(v bool, label string) string {
	if v {
		return label
	}
	return "-"
}

func disksSummary(v any) string {
	disks, ok := v.([]any)
	if !ok {
		return ""
	}
	parts := make([]string, 0, len(disks))
	for _, item := range disks {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		part := digString(m, "device") + " " + digString(m, "free") + " free of " + digString(m, "total")
		if pct := digString(m, "percent"); pct != "" {
			part += " (" + pct + "% used)"
		}
		parts = append(parts, strings.TrimSpace(part))
	}
	return strings.Join(parts, "; ")
}

func uptime(boot any) string {
	secs := asFloat(boot)
	if secs <= 0 {
		return ""
	}
	up := time.Since(time.Unix(int64(secs), 0))
	if up < 0 {
		return ""
	}
	return humanSeconds(up.Seconds()) + " (booted " + time.Unix(int64(secs), 0).UTC().Format("2006-01-02 15:04 MST") + ")"
}
