package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/coff33ninja/trmm-mcp/internal/trmm"
)

type listClientsInput struct {
	Search string `json:"search,omitempty" jsonschema:"case-insensitive match on the client name"`
	Limit  int    `json:"limit,omitempty" jsonschema:"maximum clients to return (default 40, max 500)"`
}

type listSitesInput struct {
	Client string `json:"client,omitempty" jsonschema:"filter by client name or numeric id"`
	Search string `json:"search,omitempty" jsonschema:"case-insensitive match on the site name"`
	Limit  int    `json:"limit,omitempty" jsonschema:"maximum sites to return (default 40, max 500)"`
}

type alertsInput struct {
	Top            int      `json:"top,omitempty" jsonschema:"return only the N most recent unresolved alerts plus a total count"`
	Client         string   `json:"client,omitempty" jsonschema:"filter by client name or numeric id"`
	Severity       []string `json:"severity,omitempty" jsonschema:"filter by severity; values are error, warning or info"`
	Days           int      `json:"days,omitempty" jsonschema:"only alerts from the last N days"`
	UnresolvedOnly bool     `json:"unresolved_only,omitempty" jsonschema:"hide resolved alerts"`
	HideSnoozed    bool     `json:"hide_snoozed,omitempty" jsonschema:"hide snoozed alerts"`
	Limit          int      `json:"limit,omitempty" jsonschema:"maximum alerts to render (default 40, max 500)"`
}

type auditLogInput struct {
	Agent      string `json:"agent,omitempty" jsonschema:"filter by agent_id or hostname"`
	Client     string `json:"client,omitempty" jsonschema:"filter by client name or numeric id"`
	User       string `json:"user,omitempty" jsonschema:"filter by the username that performed the action"`
	Action     string `json:"action,omitempty" jsonschema:"filter by action, for example script_run, cmd_run, task_run"`
	Days       int    `json:"days,omitempty" jsonschema:"only entries from the last N days"`
	Page       int    `json:"page,omitempty" jsonschema:"page number starting at 1"`
	Rows       int    `json:"rows,omitempty" jsonschema:"rows per page (default 25, max 200)"`
	SortBy     string `json:"sort_by,omitempty" jsonschema:"entry_time (default), username, action or object_type"`
	Descending *bool  `json:"descending,omitempty" jsonschema:"newest first (default true)"`
}

type pendingActionsInput struct {
	Agent string `json:"agent,omitempty" jsonschema:"optional agent_id or hostname; omit for all agents"`
	Limit int    `json:"limit,omitempty" jsonschema:"maximum actions to return (default 40, max 500)"`
}

type listScriptsInput struct {
	Search   string `json:"search,omitempty" jsonschema:"case-insensitive match on name, description, category or filename"`
	Shell    string `json:"shell,omitempty" jsonschema:"filter by shell, for example powershell, cmd, python, bash"`
	Category string `json:"category,omitempty" jsonschema:"case-insensitive match on the category"`
	Platform string `json:"platform,omitempty" jsonschema:"filter by supported platform, for example windows or linux"`
	Limit    int    `json:"limit,omitempty" jsonschema:"maximum scripts to return (default 40, max 500)"`
}

type getScriptInput struct {
	Script string `json:"script" jsonschema:"numeric script id or (part of) the script name"`
}

type listTasksInput struct {
	Agent string `json:"agent,omitempty" jsonschema:"optional agent_id or hostname to show only that agent's tasks"`
	Limit int    `json:"limit,omitempty" jsonschema:"maximum tasks to return (default 40, max 500)"`
}

func (s *Server) registerFleetTools(srv *mcp.Server) {
	addReadTool(srv, "trmm_list_clients",
		"List Tactical RMM clients with their sites, agent counts and maintenance state.",
		s.toolListClients)
	addReadTool(srv, "trmm_list_sites",
		"List sites, optionally filtered by client, with agent counts and maintenance state.",
		s.toolListSites)
	addReadTool(srv, "trmm_list_alerts",
		"List Tactical RMM alerts with severity, agent and resolution state. Use top=N for just the newest unresolved alerts.",
		s.toolListAlerts)
	addReadTool(srv, "trmm_audit_log",
		"Search the Tactical RMM audit log (script runs, commands, task runs, logins) with server-side pagination.",
		s.toolAuditLog)
	addReadTool(srv, "trmm_pending_actions",
		"List pending actions such as scheduled reboots and pending script runs, for all agents or one agent.",
		s.toolPendingActions)
	addReadTool(srv, "trmm_list_scripts",
		"Browse the script library; returns ids accepted by trmm_run_script. No script test or dry-run tool is available.",
		s.toolListScripts)
	addReadTool(srv, "trmm_get_script",
		"Read one script definition including its script body, shell, arguments and timeout.",
		s.toolGetScript)
	addReadTool(srv, "trmm_list_tasks",
		"List automated tasks (scheduled scripts and commands), optionally for one agent.",
		s.toolListTasks)
}

func (s *Server) toolListClients(ctx context.Context, _ *mcp.CallToolRequest, in listClientsInput) (*mcp.CallToolResult, any, error) {
	clients, err := s.listClients(ctx)
	if err != nil {
		return nil, nil, err
	}
	needle := strings.ToLower(strings.TrimSpace(in.Search))
	filtered := clients[:0]
	for _, c := range clients {
		if needle == "" || strings.Contains(strings.ToLower(c.Name), needle) {
			filtered = append(filtered, c)
		}
	}
	sort.Slice(filtered, func(i, j int) bool { return strings.ToLower(filtered[i].Name) < strings.ToLower(filtered[j].Name) })

	limit := s.limit(in.Limit)
	rows := make([][]string, 0, min(limit, len(filtered)))
	for i, c := range filtered {
		if i == limit {
			break
		}
		siteNames := make([]string, 0, len(c.Sites))
		for _, site := range c.Sites {
			siteNames = append(siteNames, site.Name)
		}
		rows = append(rows, []string{
			fmt.Sprint(c.ID), c.Name, fmt.Sprint(len(c.Sites)), fmt.Sprint(c.AgentCount),
			boolCell(c.MaintenanceMode), clip(strings.Join(siteNames, ", "), 70),
		})
	}
	out := table([]string{"ID", "CLIENT", "SITES", "AGENTS", "MAINT", "SITE NAMES"}, rows)
	if note := listNote(len(rows), len(filtered)); note != "" {
		out += "\n\n" + note
	}
	return s.respond(out)
}

func (s *Server) toolListSites(ctx context.Context, _ *mcp.CallToolRequest, in listSitesInput) (*mcp.CallToolResult, any, error) {
	raw, err := s.api.Get(ctx, "/clients/sites/", nil)
	if err != nil {
		return nil, nil, err
	}
	var sites []trmm.Site
	if err := json.Unmarshal(raw, &sites); err != nil {
		return nil, nil, fmt.Errorf("decode sites: %w", err)
	}

	clientID := 0
	clientName := ""
	if strings.TrimSpace(in.Client) != "" {
		id, name, err := s.resolveClientID(ctx, in.Client)
		if err != nil {
			return nil, nil, err
		}
		clientID, clientName = id, name
	}

	needle := strings.ToLower(strings.TrimSpace(in.Search))
	filtered := sites[:0]
	for _, site := range sites {
		if clientID != 0 && site.Client != clientID {
			continue
		}
		if needle != "" && !strings.Contains(strings.ToLower(site.Name), needle) {
			continue
		}
		filtered = append(filtered, site)
	}
	sort.Slice(filtered, func(i, j int) bool {
		if filtered[i].ClientName == filtered[j].ClientName {
			return filtered[i].Name < filtered[j].Name
		}
		return filtered[i].ClientName < filtered[j].ClientName
	})

	// Sites do not carry an agent count, so derive it from the agent table.
	// Keep the distinction between zero agents and an unavailable agent list.
	counts := map[[2]string]int{}
	countsAvailable := false
	var countErr error
	if agents, err := s.decodeAgentList(ctx); err != nil {
		countErr = err
	} else {
		countsAvailable = true
		for _, a := range agents {
			counts[[2]string{a.ClientName, a.SiteName}]++
		}
	}

	limit := s.limit(in.Limit)
	rows := make([][]string, 0, min(limit, len(filtered)))
	for i, site := range filtered {
		if i == limit {
			break
		}
		agentCount := "unknown"
		if countsAvailable {
			agentCount = fmt.Sprint(counts[[2]string{site.ClientName, site.Name}])
		}
		rows = append(rows, []string{
			fmt.Sprint(site.ID), site.Name, site.ClientName, agentCount,
			boolCell(site.MaintenanceMode),
		})
	}
	out := table([]string{"ID", "SITE", "CLIENT", "AGENTS", "MAINT"}, rows)
	if !countsAvailable {
		out += "\n\nAgent counts unavailable: " + clip(countErr.Error(), 180)
	}
	if clientName != "" {
		out = "Client: " + clientName + " (id " + fmt.Sprint(clientID) + ")\n\n" + out
	}
	if note := listNote(len(rows), len(filtered)); note != "" {
		out += "\n\n" + note
	}
	return s.respond(out)
}

func (s *Server) toolListAlerts(ctx context.Context, _ *mcp.CallToolRequest, in alertsInput) (*mcp.CallToolResult, any, error) {
	body := map[string]any{}
	if in.Top > 0 {
		body["top"] = in.Top
	} else {
		if strings.TrimSpace(in.Client) != "" {
			id, _, err := s.resolveClientID(ctx, in.Client)
			if err != nil {
				return nil, nil, err
			}
			body["clientFilter"] = []int{id}
		}
		if len(in.Severity) > 0 {
			body["severityFilter"] = in.Severity
		}
		if in.Days > 0 {
			body["timeFilter"] = in.Days
		}
		if in.UnresolvedOnly {
			body["resolvedFilter"] = false
		}
		if in.HideSnoozed {
			body["snoozedFilter"] = false
		}
	}

	raw, err := s.api.Patch(ctx, "/alerts/", body)
	if err != nil {
		return nil, nil, err
	}

	var alerts []trmm.Alert
	count := 0
	trimmed := strings.TrimSpace(string(raw))
	if strings.HasPrefix(trimmed, "{") {
		var envelope struct {
			Count  int          `json:"alerts_count"`
			Alerts []trmm.Alert `json:"alerts"`
		}
		if err := json.Unmarshal(raw, &envelope); err != nil {
			return nil, nil, fmt.Errorf("decode alerts: %w", err)
		}
		alerts, count = envelope.Alerts, envelope.Count
	} else {
		if err := json.Unmarshal(raw, &alerts); err != nil {
			return nil, nil, fmt.Errorf("decode alerts: %w", err)
		}
		count = len(alerts)
	}

	limit := s.limit(in.Limit)
	rows := make([][]string, 0, min(limit, len(alerts)))
	for i, a := range alerts {
		if i == limit {
			break
		}
		where := a.Hostname
		if where == "" {
			where = joinNonEmpty("/", a.Client, a.Site)
		}
		state := "open"
		switch {
		case a.Resolved:
			state = "resolved"
		case a.Snoozed:
			state = "snoozed"
		}
		rows = append(rows, []string{
			clip(a.AlertTime, 30), strings.ToUpper(dash(a.Severity)), dash(where), clip(a.Message, 110), state,
		})
	}

	out := fmt.Sprintf("Alerts: %d unresolved/open in total\n\n", count)
	out += table([]string{"TIME", "SEVERITY", "AGENT", "MESSAGE", "STATE"}, rows)
	if note := listNote(len(rows), len(alerts)); note != "" {
		out += "\n\n" + note
	}
	return s.respond(out)
}

func (s *Server) toolAuditLog(ctx context.Context, _ *mcp.CallToolRequest, in auditLogInput) (*mcp.CallToolResult, any, error) {
	sortBy := strings.TrimSpace(in.SortBy)
	switch sortBy {
	case "", "entry_time", "username", "action", "object_type":
		if sortBy == "" {
			sortBy = "entry_time"
		}
	default:
		return nil, nil, fmt.Errorf("sort_by %q must be entry_time, username, action or object_type", in.SortBy)
	}

	rowsPerPage := in.Rows
	if rowsPerPage <= 0 {
		rowsPerPage = 25
	}
	if rowsPerPage > 200 {
		rowsPerPage = 200
	}
	page := in.Page
	if page <= 0 {
		page = 1
	}
	descending := true
	if in.Descending != nil {
		descending = *in.Descending
	}

	body := map[string]any{
		"pagination": map[string]any{
			"page":        page,
			"rowsPerPage": rowsPerPage,
			"sortBy":      sortBy,
			"descending":  descending,
		},
	}
	if strings.TrimSpace(in.Agent) != "" {
		ref, err := s.resolveAgent(ctx, in.Agent)
		if err != nil {
			return nil, nil, err
		}
		body["agentFilter"] = []string{ref.ID}
	}
	if strings.TrimSpace(in.Client) != "" {
		id, _, err := s.resolveClientID(ctx, in.Client)
		if err != nil {
			return nil, nil, err
		}
		body["clientFilter"] = []int{id}
	}
	if strings.TrimSpace(in.User) != "" {
		body["userFilter"] = []string{in.User}
	}
	if strings.TrimSpace(in.Action) != "" {
		body["actionFilter"] = []string{in.Action}
	}
	if in.Days > 0 {
		body["timeFilter"] = in.Days
	}

	raw, err := s.api.Patch(ctx, "/logs/audit/", body)
	if err != nil {
		return nil, nil, err
	}
	var payload struct {
		AuditLogs []map[string]any `json:"audit_logs"`
		Total     int              `json:"total"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, nil, fmt.Errorf("decode audit log: %w", err)
	}

	rows := make([][]string, 0, len(payload.AuditLogs))
	for _, entry := range payload.AuditLogs {
		object := joinNonEmpty(" ", digString(entry, "object_type"), digString(entry, "object"))
		rows = append(rows, []string{
			clip(digString(entry, "entry_time"), 30),
			clip(digString(entry, "username"), 20),
			dash(digString(entry, "action")),
			clip(dash(object), 45),
			clip(digString(entry, "agent_id"), 20),
		})
	}
	out := fmt.Sprintf("Audit log page %d (%d rows of %d total)\n\n", page, len(rows), payload.Total)
	out += table([]string{"TIME", "USER", "ACTION", "OBJECT", "AGENT"}, rows)
	return s.respond(out)
}

func (s *Server) toolPendingActions(ctx context.Context, _ *mcp.CallToolRequest, in pendingActionsInput) (*mcp.CallToolResult, any, error) {
	path := "/logs/pendingactions/"
	if strings.TrimSpace(in.Agent) != "" {
		ref, err := s.resolveAgent(ctx, in.Agent)
		if err != nil {
			return nil, nil, err
		}
		path = fmt.Sprintf("/agents/%s/pendingactions/", url.PathEscape(ref.ID))
	}
	raw, err := s.api.Get(ctx, path, nil)
	if err != nil {
		return nil, nil, err
	}
	var actions []map[string]any
	if err := json.Unmarshal(raw, &actions); err != nil {
		return nil, nil, fmt.Errorf("decode pending actions: %w", err)
	}

	limit := s.limit(in.Limit)
	rows := make([][]string, 0, min(limit, len(actions)))
	for i, action := range actions {
		if i == limit {
			break
		}
		rows = append(rows, []string{
			fmt.Sprint(i + 1),
			dash(digString(action, "hostname")),
			dash(digString(action, "action_type")),
			clip(digString(action, "description"), 90),
			clip(digString(action, "due"), 30),
		})
	}
	out := fmt.Sprintf("Pending actions: %d\n\n", len(actions))
	out += table([]string{"#", "AGENT", "TYPE", "DESCRIPTION", "DUE"}, rows)
	if note := listNote(len(rows), len(actions)); note != "" {
		out += "\n\n" + note
	}
	return s.respond(out)
}

func (s *Server) toolListScripts(ctx context.Context, _ *mcp.CallToolRequest, in listScriptsInput) (*mcp.CallToolResult, any, error) {
	scripts, err := s.listScripts(ctx)
	if err != nil {
		return nil, nil, err
	}
	needle := strings.ToLower(strings.TrimSpace(in.Search))
	shell := strings.ToLower(strings.TrimSpace(in.Shell))
	category := strings.ToLower(strings.TrimSpace(in.Category))
	platform := strings.ToLower(strings.TrimSpace(in.Platform))

	filtered := scripts[:0]
	for _, sc := range scripts {
		if needle != "" {
			haystack := strings.ToLower(strings.Join([]string{sc.Name, sc.Description, sc.Category, sc.Filename}, " "))
			if !strings.Contains(haystack, needle) {
				continue
			}
		}
		if shell != "" && !strings.EqualFold(sc.Shell, shell) {
			continue
		}
		if category != "" && !strings.Contains(strings.ToLower(sc.Category), category) {
			continue
		}
		if platform != "" {
			found := false
			for _, p := range sc.SupportedPlatforms {
				if strings.EqualFold(p, platform) {
					found = true
					break
				}
			}
			if !found {
				continue
			}
		}
		filtered = append(filtered, sc)
	}
	sort.Slice(filtered, func(i, j int) bool {
		if filtered[i].Category == filtered[j].Category {
			return strings.ToLower(filtered[i].Name) < strings.ToLower(filtered[j].Name)
		}
		return filtered[i].Category < filtered[j].Category
	})

	limit := s.limit(in.Limit)
	rows := make([][]string, 0, min(limit, len(filtered)))
	for i, sc := range filtered {
		if i == limit {
			break
		}
		rows = append(rows, []string{
			fmt.Sprint(sc.ID), clip(sc.Name, 55), sc.Shell, clip(sc.Category, 30),
			clip(strings.Join(sc.SupportedPlatforms, ","), 18), fmt.Sprint(sc.DefaultTimeout),
			clip(sc.Description, 70),
		})
	}
	out := fmt.Sprintf("Scripts: %d of %d shown\n\n", len(rows), len(filtered))
	out += table([]string{"ID", "NAME", "SHELL", "CATEGORY", "PLATFORMS", "TIMEOUT", "DESCRIPTION"}, rows)
	if note := listNote(len(rows), len(filtered)); note != "" {
		out += "\n\n" + note
	}
	return s.respond(out)
}

func (s *Server) toolGetScript(ctx context.Context, _ *mcp.CallToolRequest, in getScriptInput) (*mcp.CallToolResult, any, error) {
	script, err := s.resolveScript(ctx, in.Script)
	if err != nil {
		return nil, nil, err
	}
	// The list serializer has no body; fetch the detail record for it.
	if script.ScriptBody == "" {
		raw, err := s.api.Get(ctx, fmt.Sprintf("/scripts/%d/", script.ID), nil)
		if err != nil {
			return nil, nil, err
		}
		var detail trmm.Script
		if err := json.Unmarshal(raw, &detail); err != nil {
			return nil, nil, fmt.Errorf("decode script %d: %w", script.ID, err)
		}
		script = detail
	}

	pairs := [][2]string{
		{"ID", fmt.Sprint(script.ID)},
		{"Name", script.Name},
		{"Shell", script.Shell},
		{"Category", script.Category},
		{"Platforms", strings.Join(script.SupportedPlatforms, ", ")},
		{"Default timeout", fmt.Sprintf("%ds", script.DefaultTimeout)},
		{"Run as user", fmt.Sprint(script.RunAsUser)},
		{"Arguments", strings.Join(script.Args, " ")},
		{"Description", script.Description},
	}
	out := kv(pairs)
	if strings.TrimSpace(script.ScriptBody) != "" {
		out += "\n\n--- script body ---\n" + strings.TrimSpace(script.ScriptBody)
	}
	return s.respond(out)
}

func (s *Server) toolListTasks(ctx context.Context, _ *mcp.CallToolRequest, in listTasksInput) (*mcp.CallToolResult, any, error) {
	raw, err := s.api.Get(ctx, "/tasks/", nil)
	if err != nil {
		return nil, nil, err
	}
	var tasks []map[string]any
	if err := json.Unmarshal(raw, &tasks); err != nil {
		return nil, nil, fmt.Errorf("decode tasks: %w", err)
	}

	agentFilter := ""
	if strings.TrimSpace(in.Agent) != "" {
		ref, err := s.resolveAgent(ctx, in.Agent)
		if err != nil {
			return nil, nil, err
		}
		agentFilter = ref.ID
	}

	limit := s.limit(in.Limit)
	rows := make([][]string, 0, min(limit, len(tasks)))
	shown := 0
	for _, task := range tasks {
		if agentFilter != "" && digString(task, "agent") != agentFilter {
			continue
		}
		if shown == limit {
			break
		}
		agentID := digString(task, "agent")
		scope := "policy " + digString(task, "policy")
		if agentID != "" {
			scope = "agent " + clip(agentID, 16)
		}
		rows = append(rows, []string{
			asString(task["id"]),
			clip(digString(task, "name"), 45),
			dash(digString(task, "task_type")),
			clip(digString(task, "schedule"), 35),
			boolCell(asBool(task["enabled"])),
			scope,
		})
		shown++
	}
	out := table([]string{"ID", "NAME", "TYPE", "SCHEDULE", "ENABLED", "SCOPE"}, rows)
	if len(rows) == 0 {
		out = "No automated tasks found."
	}
	return s.respond(out)
}

func boolCell(v bool) string {
	if v {
		return "yes"
	}
	return "no"
}
