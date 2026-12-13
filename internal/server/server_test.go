package server

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/coff33ninja/trmm-mcp/internal/config"
	"github.com/coff33ninja/trmm-mcp/internal/releases"
	"github.com/coff33ninja/trmm-mcp/internal/trmm"
	"github.com/coff33ninja/trmm-mcp/internal/version"
)

const (
	testAgentID   = "JgtGHPKgAZYtgplxgFEoaKyodnJvByZbrKMGaRkk"
	testAgentID2  = "AAAAGHPKgAZYtgplxgFEoaKyodnJvByZbrKMGaRkk"
	testAgentName = "KUSANAGI"
)

// fakeRMM serves the subset of the Tactical API that the tests touch.
func fakeRMM(t *testing.T, failAgentList ...bool) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()

	writeJSON := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(v); err != nil {
			t.Errorf("encode: %v", err)
		}
	}

	mux.HandleFunc("GET /core/dashinfo/", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, map[string]any{"trmm_version": "1.6.1", "latest_trmm_ver": "1.6.1"})
	})
	mux.HandleFunc("GET /core/version/", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, "1.6.1")
	})
	mux.HandleFunc("GET /agents/{$}", func(w http.ResponseWriter, _ *http.Request) {
		if len(failAgentList) > 0 && failAgentList[0] {
			http.Error(w, `{"detail":"agent list temporarily unavailable"}`, http.StatusServiceUnavailable)
			return
		}
		writeJSON(w, []map[string]any{
			{
				"agent_id": testAgentID, "hostname": testAgentName, "status": "online",
				"client_name": "Private", "site_name": "ONSITE", "monitoring_type": "server",
				"operating_system": "Windows Server 2022", "last_seen": "2026-12-13T10:22:54",
				"checks":                map[string]any{"total": 3, "failing": 1},
				"pending_actions_count": 2,
			},
			{
				"agent_id": testAgentID2, "hostname": "OFFICE-PC", "status": "offline",
				"client_name": "REMOTE", "site_name": "OFFSITE", "monitoring_type": "workstation",
				"operating_system": "Windows 11", "maintenance_mode": true,
				"checks": map[string]any{"total": 0},
			},
		})
	})
	mux.HandleFunc("GET /agents/{id}/", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{
			"agent_id": r.PathValue("id"), "hostname": testAgentName, "status": "online",
			"client": "Private", "site_name": "ONSITE", "monitoring_type": "server",
			"operating_system": "Windows Server 2022", "plat": "windows", "goarch": "amd64",
			"version": "2.8.0", "cpu_model": "Xeon", "total_ram": "32", "boot_time": float64(time.Now().Add(-48 * time.Hour).Unix()),
			"disks":     []map[string]any{{"device": "C:", "free": "30 GB", "total": "100 GB", "percent": 70}},
			"local_ips": "10.0.0.5", "last_seen": "2026-12-13T10:22:54",
			"checks":     map[string]any{"total": 1, "failing": 0},
			"services":   []any{map[string]any{"name": "Spooler"}},
			"wmi_detail": map[string]any{"cpu": []any{}},
		})
	})
	mux.HandleFunc("GET /agents/{id}/processes/", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, []map[string]any{
			{"name": "chrome.exe", "pid": 10, "membytes": 500 << 20, "username": "alice", "cpu_percent": "2.5"},
			{"name": "svchost.exe", "pid": 11, "membytes": 100 << 20, "username": "SYSTEM", "cpu_percent": 0.1},
		})
	})
	mux.HandleFunc("POST /agents/{id}/cmd/", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["cmd"] != "whoami" {
			t.Errorf("cmd = %v", body["cmd"])
		}
		if body["shell"] != "cmd" {
			t.Errorf("shell = %v", body["shell"])
		}
		if body["timeout"] != float64(30) {
			t.Errorf("timeout = %v", body["timeout"])
		}
		// Tactical returns the raw command output as a bare JSON string.
		writeJSON(w, "nt authority\\system\r\n")
	})
	mux.HandleFunc("GET /clients/", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, []map[string]any{
			{"id": 1, "name": "Private", "agent_count": 1, "sites": []map[string]any{{"id": 1, "name": "ONSITE"}}},
			{"id": 2, "name": "REMOTE", "agent_count": 1, "sites": []map[string]any{{"id": 2, "name": "OFFSITE"}}},
		})
	})
	mux.HandleFunc("GET /clients/sites/", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, []map[string]any{
			{"id": 1, "name": "ONSITE", "client": 1, "client_name": "Private"},
			{"id": 2, "name": "OFFSITE", "client": 2, "client_name": "REMOTE"},
		})
	})
	mux.HandleFunc("GET /scripts/", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, []map[string]any{
			{"id": 7, "name": "Disk Cleanup", "description": "cleans temp files", "shell": "powershell", "category": "Maintenance", "default_timeout": 120, "supported_platforms": []string{"windows"}},
		})
	})
	mux.HandleFunc("GET /tasks/", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, []map[string]any{})
	})
	mux.HandleFunc("GET /logs/pendingactions/", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, []map[string]any{})
	})
	mux.HandleFunc("PATCH /alerts/", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, map[string]any{"alerts_count": 0, "alerts": []any{}})
	})
	mux.HandleFunc("PATCH /logs/audit/", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, map[string]any{"audit_logs": []any{}, "total": 0})
	})

	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func newTestSession(t *testing.T, allowWrite bool, tune func(*config.Config), failAgentList ...bool) *mcp.ClientSession {
	return newTestSessionWithReleaseClient(t, allowWrite, tune, nil, failAgentList...)
}

func newTestSessionWithReleaseClient(t *testing.T, allowWrite bool, tune func(*config.Config), releaseClient *releases.Client, failAgentList ...bool) *mcp.ClientSession {
	t.Helper()
	backend := fakeRMM(t, failAgentList...)

	cfg := config.Default()
	cfg.Tactical.BaseURL = backend.URL
	cfg.Tactical.APIKey = "test-key"
	cfg.Tactical.AllowWrite = allowWrite
	if tune != nil {
		tune(&cfg)
	}

	api, err := trmm.New(trmm.Options{
		BaseURL: cfg.Tactical.BaseURL,
		APIKey:  cfg.Tactical.APIKey,
		Timeout: 10 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	srv := NewWithReleaseClient(cfg, api, logger, releaseClient)

	ctx := context.Background()
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	ss, err := srv.Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatalf("server connect: %v", err)
	}
	t.Cleanup(func() { _ = ss.Close() })

	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "0.0.1"}, nil)
	cs, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

func listToolNames(t *testing.T, cs *mcp.ClientSession) map[string]*mcp.Tool {
	t.Helper()
	res, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	tools := make(map[string]*mcp.Tool, len(res.Tools))
	for _, tool := range res.Tools {
		if _, dup := tools[tool.Name]; dup {
			t.Fatalf("duplicate tool %q", tool.Name)
		}
		tools[tool.Name] = tool
	}
	return tools
}

func callTool(t *testing.T, cs *mcp.ClientSession, name string, args map[string]any) string {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if res.IsError {
		t.Fatalf("%s returned an error result: %+v", name, res.Content)
	}
	var b strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			b.WriteString(tc.Text)
		}
	}
	return b.String()
}

func callToolExpectError(t *testing.T, cs *mcp.ClientSession, name string, args map[string]any) string {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		return err.Error()
	}
	if !res.IsError {
		t.Fatalf("%s: expected an error result, got %+v", name, res.Content)
	}
	var b strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			b.WriteString(tc.Text)
		}
	}
	return b.String()
}

func TestServerInfoIncludesMCPBuildIdentity(t *testing.T) {
	cs := newTestSession(t, false, nil)
	got := callTool(t, cs, "trmm_server_info", map[string]any{})
	want := "MCP server: " + version.String()
	if !strings.Contains(got, want) {
		t.Fatalf("trmm_server_info output missing build identity %q:\n%s", want, got)
	}
}

func TestProjectInfoIdentifiesIndependentProduct(t *testing.T) {
	cs := newTestSession(t, false, nil)
	out := callTool(t, cs, "project_info", map[string]any{})
	for _, want := range []string{"Agent Systems Bridge", "\"independent\": true", "\"tactical_rmm_affiliation\": false", "release_manifest_schema"} {
		if !strings.Contains(out, want) {
			t.Fatalf("project_info missing %q:\n%s", want, out)
		}
	}
}

func TestUpdaterActivationInfoIsPlatformScoped(t *testing.T) {
	helper := embeddedUpdater{Name: "trmm-mcp.exe", Available: true, Path: "C:\\Tools\\trmm-mcp.exe"}
	windows := embeddedUpdaterActivationInfoForOS(helper, "windows")
	if windows["updater_activation_platform"] != "windows" || windows["updater_activation_supported"] != true || windows["updater_installation_supported"] != true {
		t.Fatalf("Windows portable activation should be supported: %#v", windows)
	}
	if windows["updater_activation_requires_explicit_approval"] != true || windows["updater_activation_requires_server_stopped"] != true {
		t.Fatalf("Windows activation safety requirements missing: %#v", windows)
	}
	if windows["updater_activation_reverifies_signature"] != true || windows["updater_activation_retains_rollback"] != true {
		t.Fatalf("Windows activation integrity/rollback guarantees missing: %#v", windows)
	}
	if windows["updater_activation_msi_managed_installs_supported"] != false || windows["updater_activation_program_files_supported"] != false {
		t.Fatalf("managed installation guards missing: %#v", windows)
	}
	command, ok := windows["updater_activation_command_template"].([]string)
	if !ok || len(command) != 8 || command[0] != helper.Path || command[1] != "update" || command[2] != "activate" || command[7] != "--yes" {
		t.Fatalf("unexpected Windows activation command template: %#v", windows["updater_activation_command_template"])
	}
	linux := embeddedUpdaterActivationInfoForOS(helper, "linux")
	if linux["updater_activation_supported"] != false || linux["updater_installation_supported"] != false {
		t.Fatalf("Linux portable activation must remain unsupported: %#v", linux)
	}
	linuxCommand, commandOK := linux["updater_activation_command_template"].([]string)
	if !commandOK || linuxCommand != nil || !strings.Contains(linux["updater_activation_scope"].(string), "not supported") {
		t.Fatalf("Linux activation scope/command is misleading: %#v", linux)
	}
	darwin := embeddedUpdaterActivationInfoForOS(helper, "darwin")
	darwinCommand, darwinCommandOK := darwin["updater_activation_command_template"].([]string)
	if darwin["updater_activation_platform"] != "darwin" || darwin["updater_activation_supported"] != false || !darwinCommandOK || darwinCommand != nil {
		t.Fatalf("macOS portable activation must remain unsupported: %#v", darwin)
	}
	if linux["mcp_update_check_read_only"] != true {
		t.Fatalf("MCP update check must remain read-only: %#v", linux)
	}
}

func TestProjectInfoReportsUpdaterActivation(t *testing.T) {
	cs := newTestSession(t, false, nil)
	out := callTool(t, cs, "project_info", map[string]any{})
	var info map[string]any
	if err := json.Unmarshal([]byte(out), &info); err != nil {
		t.Fatalf("decode project_info: %v\n%s", err, out)
	}
	if _, ok := info["updater_activation_platform"].(string); !ok {
		t.Fatalf("project_info missing activation platform: %s", out)
	}
	if _, ok := info["updater_activation_supported"].(bool); !ok {
		t.Fatalf("project_info missing platform-scoped activation support: %s", out)
	}
	if info["mcp_update_check_read_only"] != true || info["updater_activation_requires_explicit_approval"] == nil {
		t.Fatalf("project_info missing update safety metadata: %s", out)
	}
	if info["updater_package_managed_update_guidance"] == nil {
		t.Fatalf("project_info missing package-manager guidance: %s", out)
	}
}
func TestToolRegistration(t *testing.T) {
	cs := newTestSession(t, true, nil)
	tools := listToolNames(t, cs)

	wantRead := []string{
		"project_info", "release_latest", "release_history", "release_notes", "update_check",
		"trmm_server_info", "trmm_api_get",
		"trmm_list_clients", "trmm_list_sites", "trmm_list_alerts", "trmm_audit_log",
		"trmm_pending_actions", "trmm_list_scripts", "trmm_get_script", "trmm_list_tasks",
		"trmm_list_agents", "trmm_get_agent", "trmm_agent_checks", "trmm_agent_history",
		"trmm_agent_processes", "trmm_agent_services", "trmm_agent_software",
		"trmm_agent_updates", "trmm_agent_eventlog",
	}
	wantWrite := []string{
		"trmm_run_command", "trmm_run_script", "trmm_run_checks", "trmm_run_task",
		"trmm_reboot_agent", "trmm_install_updates", "trmm_scan_updates",
		"trmm_service_action", "trmm_add_agent_note", "trmm_cancel_pending_action",
	}
	for _, name := range append(wantRead, wantWrite...) {
		tool, ok := tools[name]
		if !ok {
			t.Fatalf("missing tool %q", name)
		}
		if tool.Description == "" {
			t.Errorf("%s has no description", name)
		}
		if tool.InputSchema == nil {
			t.Errorf("%s has no input schema", name)
		}
	}
	if len(tools) != len(wantRead)+len(wantWrite) {
		t.Fatalf("registered %d tools, expected %d", len(tools), len(wantRead)+len(wantWrite))
	}
	for _, name := range wantRead {
		if a := tools[name].Annotations; a == nil || !a.ReadOnlyHint {
			t.Errorf("%s should be marked read-only", name)
		}
	}
}

func TestWriteToolsHiddenWhenDisabled(t *testing.T) {
	cs := newTestSession(t, false, nil)
	tools := listToolNames(t, cs)
	for _, name := range []string{"trmm_run_command", "trmm_reboot_agent", "trmm_install_updates", "trmm_service_action"} {
		if _, ok := tools[name]; ok {
			t.Fatalf("%s should not be registered when allow_write is false", name)
		}
	}
	if _, ok := tools["trmm_list_agents"]; !ok {
		t.Fatal("read tools should stay registered")
	}
}

func TestServerInfo(t *testing.T) {
	cs := newTestSession(t, true, nil)
	out := callTool(t, cs, "trmm_server_info", nil)
	for _, want := range []string{"1.6.1", "Clients: 2", "Agents: 2 (online 1, maintenance 1)", "Scripts: 1", "Write actions: enabled"} {
		if !strings.Contains(out, want) {
			t.Fatalf("output missing %q:\n%s", want, out)
		}
	}
}

func TestListAgentsAndFilters(t *testing.T) {
	cs := newTestSession(t, true, nil)
	out := callTool(t, cs, "trmm_list_agents", nil)
	for _, want := range []string{"KUSANAGI", "ONLINE", "OFFICE-PC", "OFFLINE", "maint", "1 failing", testAgentID} {
		if !strings.Contains(out, want) {
			t.Fatalf("output missing %q:\n%s", want, out)
		}
	}

	filtered := callTool(t, cs, "trmm_list_agents", map[string]any{"client": "remote"})
	if !strings.Contains(filtered, "OFFICE-PC") || strings.Contains(filtered, "KUSANAGI") {
		t.Fatalf("client filter failed:\n%s", filtered)
	}

	search := callTool(t, cs, "trmm_list_agents", map[string]any{"search": "server 2022"})
	if !strings.Contains(search, "KUSANAGI") || strings.Contains(search, "OFFICE-PC") {
		t.Fatalf("search failed:\n%s", search)
	}
}

func TestListSitesCountsAgents(t *testing.T) {
	cs := newTestSession(t, true, nil)
	out := callTool(t, cs, "trmm_list_sites", nil)
	if !strings.Contains(out, "ONSITE") || !strings.Contains(out, "Private") {
		t.Fatalf("site listing looks wrong:\n%s", out)
	}
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) > 3 && fields[1] == "ONSITE" {
			if fields[3] != "1" {
				t.Fatalf("ONSITE agent count = %q, want 1:\n%s", fields[3], out)
			}
			return
		}
	}
	t.Fatalf("ONSITE row not found:\n%s", out)
}

func TestListSitesShowsUnknownCountsWhenAgentListUnavailable(t *testing.T) {
	cs := newTestSession(t, true, nil, true)
	out := callTool(t, cs, "trmm_list_sites", nil)
	if !strings.Contains(out, "ONSITE") || !strings.Contains(out, "unknown") {
		t.Fatalf("expected site names and unknown counts:\n%s", out)
	}
	if !strings.Contains(out, "Agent counts unavailable") || !strings.Contains(out, "503") {
		t.Fatalf("expected an explanatory unavailable-count note:\n%s", out)
	}
}
func TestGetAgentResolvesHostname(t *testing.T) {
	cs := newTestSession(t, true, nil)
	out := callTool(t, cs, "trmm_get_agent", map[string]any{"agent": "kusanagi"})
	for _, want := range []string{"Hostname:", "KUSANAGI", "Agent ID:", testAgentID, "Uptime:", "C: 30 GB free of 100 GB", "1 total"} {
		if !strings.Contains(out, want) {
			t.Fatalf("output missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "Last logged in") {
		t.Fatalf("empty last login should be omitted:\n%s", out)
	}
}

func TestUnknownAgentListsHostnames(t *testing.T) {
	cs := newTestSession(t, true, nil)
	msg := callToolExpectError(t, cs, "trmm_get_agent", map[string]any{"agent": "does-not-exist"})
	if !strings.Contains(msg, "KUSANAGI") {
		t.Fatalf("error should list known hostnames: %s", msg)
	}
}

func TestAgentProcessesSortsByMemory(t *testing.T) {
	cs := newTestSession(t, true, nil)
	out := callTool(t, cs, "trmm_agent_processes", map[string]any{"agent": testAgentName})
	if strings.Index(out, "chrome.exe") > strings.Index(out, "svchost.exe") {
		t.Fatalf("chrome should sort first:\n%s", out)
	}
	if !strings.Contains(out, "500.0 MB") {
		t.Fatalf("memory not formatted:\n%s", out)
	}
}

func TestRunCommandPassesArguments(t *testing.T) {
	cs := newTestSession(t, true, nil)
	out := callTool(t, cs, "trmm_run_command", map[string]any{
		"agent": testAgentName, "command": "whoami", "shell": "cmd", "timeout": 30,
	})
	for _, want := range []string{"--- stdout ---", "nt authority\\system", "no exit code"} {
		if !strings.Contains(out, want) {
			t.Fatalf("output missing %q:\n%s", want, out)
		}
	}
}

func TestEmptyListsRenderCleanly(t *testing.T) {
	cs := newTestSession(t, true, nil)
	for _, name := range []string{"trmm_pending_actions", "trmm_list_tasks", "trmm_list_alerts", "trmm_audit_log"} {
		out := callTool(t, cs, name, nil)
		if strings.TrimSpace(out) == "" {
			t.Fatalf("%s returned empty output", name)
		}
	}
}

func TestAPIGetRejectsFullURL(t *testing.T) {
	cs := newTestSession(t, true, nil)
	msg := callToolExpectError(t, cs, "trmm_api_get", map[string]any{"path": "https://evil.example/agents/"})
	if !strings.Contains(msg, "not a full URL") {
		t.Fatalf("expected URL rejection, got %q", msg)
	}
}

func TestOutputCap(t *testing.T) {
	cs := newTestSession(t, true, func(c *config.Config) { c.Tactical.MaxOutputBytes = 4096 })
	out := callTool(t, cs, "trmm_list_agents", nil)
	if len(out) > 4096 {
		t.Fatalf("output not capped: %d bytes", len(out))
	}
}

func TestStandaloneServerOnlyExposesProjectAndReleaseTools(t *testing.T) {
	cfg := config.Default()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	srv := NewWithReleaseClient(cfg, nil, logger, nil)
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	ss, err := srv.Connect(context.Background(), serverTransport, nil)
	if err != nil {
		t.Fatalf("server connect: %v", err)
	}
	t.Cleanup(func() { _ = ss.Close() })
	client := mcp.NewClient(&mcp.Implementation{Name: "standalone-test", Version: "0.0.1"}, nil)
	cs, err := client.Connect(context.Background(), clientTransport, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	tools := listToolNames(t, cs)
	if len(tools) != 5 {
		t.Fatalf("standalone server registered %d tools, want 5: %v", len(tools), tools)
	}
	if _, ok := tools["project_info"]; !ok {
		t.Fatal("standalone server is missing project_info")
	}
	if _, ok := tools["trmm_list_agents"]; ok {
		t.Fatal("standalone server must not register Tactical tools")
	}
	out := callTool(t, cs, "project_info", map[string]any{})
	if !strings.Contains(out, "Agent Systems Bridge") {
		t.Fatalf("project_info response: %s", out)
	}
}

func TestReleaseToolsAndUpdateCheck(t *testing.T) {
	oldVersion := version.Version
	version.Version = "0.1.0-rc.1"
	t.Cleanup(func() { version.Version = oldVersion })

	releaseList := []releases.Release{
		{TagName: "v0.1.0-rc.2", Name: "Candidate 2", Body: "RC fixes", Prerelease: true, HTMLURL: "https://example.test/rc2"},
		{TagName: "v0.1.0", Name: "Stable", Body: "Stable notes", HTMLURL: "https://example.test/stable"},
	}
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/repos/coff33ninja/TRMM_MCP/releases":
			_ = json.NewEncoder(w).Encode(releaseList)
		case r.URL.Path == "/repos/coff33ninja/TRMM_MCP/releases/tags/v0.1.0":
			_ = json.NewEncoder(w).Encode(releaseList[1])
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(api.Close)
	releaseClient := releases.NewClientWithHTTP(releases.DefaultRepository, "", api.URL, api.Client())
	cs := newTestSessionWithReleaseClient(t, false, nil, releaseClient)

	latest := callTool(t, cs, "release_latest", map[string]any{"channel": "stable"})
	if !strings.Contains(latest, "v0.1.0") || !strings.Contains(latest, "Stable notes") {
		t.Fatalf("release_latest returned unexpected result: %s", latest)
	}
	history := callTool(t, cs, "release_history", map[string]any{"channel": "prerelease", "limit": 5})
	if !strings.Contains(history, "v0.1.0-rc.2") || strings.Contains(history, "v0.1.0\"") {
		t.Fatalf("release_history channel filter failed: %s", history)
	}
	notes := callTool(t, cs, "release_notes", map[string]any{"version": "0.1.0"})
	if !strings.Contains(notes, "Stable notes") {
		t.Fatalf("release_notes returned unexpected result: %s", notes)
	}
	check := callTool(t, cs, "update_check", map[string]any{"channel": "stable"})
	var checkInfo map[string]any
	if err := json.Unmarshal([]byte(check), &checkInfo); err != nil {
		t.Fatalf("decode update_check: %v\n%s", err, check)
	}
	if checkInfo["mcp_update_check_read_only"] != true {
		t.Fatalf("update_check must remain read-only: %s", check)
	}
	if _, ok := checkInfo["updater_activation_platform"].(string); !ok {
		t.Fatalf("update_check missing activation platform: %s", check)
	}
	if _, ok := checkInfo["updater_activation_supported"].(bool); !ok {
		t.Fatalf("update_check missing activation capability: %s", check)
	}
	if checkInfo["updater_package_managed_update_guidance"] == nil {
		t.Fatalf("update_check missing package-manager guidance: %s", check)
	}
	if !strings.Contains(check, "\"update_available\": true") || !strings.Contains(check, "\"latest_version\": \"0.1.0\"") {
		t.Fatalf("update_check failed to identify newer stable version: %s", check)
	}
}
