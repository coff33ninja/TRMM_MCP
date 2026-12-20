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

	"github.com/coff33ninja/trmm-mcp/docs/handbook"
	"github.com/coff33ninja/trmm-mcp/internal/config"
	"github.com/coff33ninja/trmm-mcp/internal/releases"
	"github.com/coff33ninja/trmm-mcp/internal/trmm"
	"github.com/coff33ninja/trmm-mcp/internal/version"
)

const (
	testAgentID    = "00000000" + "00000000" + "00000000" + "00000000"
	testAgentID2   = "11111111" + "11111111" + "11111111" + "11111111"
	testAgentName  = "TEST-SERVER"
	testAgentName2 = "TEST-WORKSTATION"
)

// fakeRMM serves the subset of the Tactical API that the tests touch.
func fakeRMM(t *testing.T, failAgentList ...bool) *httptest.Server {
	failures := fakeRMMFailures{}
	if len(failAgentList) > 0 {
		failures.agents = failAgentList[0]
	}
	return fakeRMMWithFailures(t, failures)
}

type fakeRMMFailures struct {
	agents  bool
	clients bool
	scripts bool
}

func fakeRMMWithFailures(t *testing.T, failures fakeRMMFailures) *httptest.Server {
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
		if failures.agents {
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
				"agent_id": testAgentID2, "hostname": testAgentName2, "status": "offline",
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
		if failures.clients {
			http.Error(w, `{"detail":"client list temporarily unavailable"}`, http.StatusServiceUnavailable)
			return
		}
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
		if failures.scripts {
			http.Error(w, `{"detail":"script list temporarily unavailable"}`, http.StatusServiceUnavailable)
			return
		}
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
	return newTestSessionWithBackend(t, backend.URL, allowWrite, tune, releaseClient)
}

func newTestSessionWithBackend(t *testing.T, baseURL string, allowWrite bool, tune func(*config.Config), releaseClient *releases.Client) *mcp.ClientSession {
	return newTestSessionWithBackendAndElicitation(t, baseURL, allowWrite, tune, releaseClient, acceptTestWrite)
}

func newTestSessionWithBackendAndElicitation(
	t *testing.T,
	baseURL string,
	allowWrite bool,
	tune func(*config.Config),
	releaseClient *releases.Client,
	elicitationHandler func(context.Context, *mcp.ElicitRequest) (*mcp.ElicitResult, error),
) *mcp.ClientSession {
	t.Helper()
	cfg := config.Default()
	cfg.Tactical.BaseURL = baseURL
	cfg.Tactical.APIKey = "test-key"
	cfg.Tactical.AllowWrite = allowWrite
	if tune != nil {
		tune(&cfg)
	}

	api, err := trmm.New(trmm.Options{
		BaseURL:           cfg.Tactical.BaseURL,
		APIKey:            cfg.Tactical.APIKey,
		Timeout:           10 * time.Second,
		AllowInsecureHTTP: true,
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

	client := mcp.NewClient(
		&mcp.Implementation{Name: "test-client", Version: "0.0.1"},
		&mcp.ClientOptions{ElicitationHandler: elicitationHandler},
	)
	cs, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

func acceptTestWrite(_ context.Context, _ *mcp.ElicitRequest) (*mcp.ElicitResult, error) {
	return &mcp.ElicitResult{
		Action:  "accept",
		Content: map[string]any{"approved": true},
	}, nil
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

func TestServerInfoShowsUnavailableInventoryAsUnknown(t *testing.T) {
	tests := []struct {
		name     string
		failures fakeRMMFailures
		want     string
	}{
		{name: "clients", failures: fakeRMMFailures{clients: true}, want: "Clients: unknown   Sites: unknown"},
		{name: "agents", failures: fakeRMMFailures{agents: true}, want: "Agents: unknown (online unknown, maintenance unknown)"},
		{name: "scripts", failures: fakeRMMFailures{scripts: true}, want: "Scripts: unknown"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			backend := fakeRMMWithFailures(t, tt.failures)
			cs := newTestSessionWithBackend(t, backend.URL, false, nil, nil)
			got := callTool(t, cs, "trmm_server_info", map[string]any{})
			if !strings.Contains(got, tt.want) || !strings.Contains(got, "warning:") {
				t.Fatalf("server info should mark unavailable %s inventory as unknown and warn:\n%s", tt.name, got)
			}
		})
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
	if windows["updater_activation_platform_capability_only"] != true || windows["updater_activation_current_installation_detected"] != false || windows["updater_activation_current_installation_supported"] != nil {
		t.Fatalf("activation metadata must distinguish platform capability from current installation detection: %#v", windows)
	}
	if !strings.Contains(windows["update_installation"].(string), "current installation type is not detected") || !strings.Contains(windows["update_installation"].(string), "Windows Installer") {
		t.Fatalf("installation guidance must not claim the current install is portable: %#v", windows["update_installation"])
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
		"trmm_server_info", "trmm_api_get", "trmm_api_compatibility", "trmm_handbook",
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

func TestEmbeddedHandbookToolAndResources(t *testing.T) {
	cs := newTestSession(t, false, nil)

	index := callTool(t, cs, "trmm_handbook", map[string]any{})
	if !strings.Contains(index, "Tactical RMM handbook") || !strings.Contains(index, "Operating principles") {
		t.Fatalf("handbook index is incomplete: %s", index)
	}

	toolMap := callTool(t, cs, "trmm_handbook", map[string]any{"section": "tool-map"})
	for _, want := range []string{"trmm_get_agent", "trmm_run_command", "Current capability gaps", "does not expose a general-purpose Tactical API client"} {
		if !strings.Contains(toolMap, want) {
			t.Fatalf("tool map missing %q: %s", want, toolMap)
		}
	}

	if msg := callToolExpectError(t, cs, "trmm_handbook", map[string]any{"section": "../../trmm-mcp.toml"}); !strings.Contains(msg, "unknown handbook section") {
		t.Fatalf("unexpected invalid-section error: %s", msg)
	}

	resource, err := cs.ReadResource(context.Background(), &mcp.ReadResourceParams{URI: handbookIndexURI})
	if err != nil {
		t.Fatalf("read handbook index resource: %v", err)
	}
	if len(resource.Contents) != 1 || !strings.Contains(resource.Contents[0].Text, "Handbook revision") {
		t.Fatalf("unexpected handbook resource: %+v", resource)
	}

	upstreamAPI, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "trmm_handbook", Arguments: map[string]any{"section": "upstream-api"}})
	if err != nil || upstreamAPI.IsError || len(upstreamAPI.Content) == 0 {
		t.Fatalf("read upstream API handbook section: result=%+v err=%v", upstreamAPI, err)
	}
	if !strings.Contains(upstreamAPI.Content[0].(*mcp.TextContent).Text, "bypass the web UI's 2FA step") {
		t.Fatalf("upstream API section missing security guidance: %+v", upstreamAPI.Content)
	}

	upstreamResource, err := cs.ReadResource(context.Background(), &mcp.ReadResourceParams{URI: handbookUpstreamAPIURI})
	if err != nil {
		t.Fatalf("read handbook upstream API resource: %v", err)
	}
	if len(upstreamResource.Contents) != 1 || !strings.Contains(upstreamResource.Contents[0].Text, "Swagger and beta API") {
		t.Fatalf("unexpected upstream API resource: %+v", upstreamResource)
	}

	toolResource, err := cs.ReadResource(context.Background(), &mcp.ReadResourceParams{URI: handbookToolMapURI})
	if err != nil {
		t.Fatalf("read handbook tool-map resource: %v", err)
	}
	if len(toolResource.Contents) != 1 || !strings.Contains(toolResource.Contents[0].Text, "trmm_list_agents") {
		t.Fatalf("unexpected tool-map resource: %+v", toolResource)
	}
}

func TestAPICompatibilityProbe(t *testing.T) {
	cs := newTestSession(t, false, nil)
	out := callTool(t, cs, "trmm_api_compatibility", map[string]any{})

	var report compatibilityReport
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatalf("decode compatibility report: %v\n%s", err, out)
	}
	if report.Status != "compatible" {
		t.Fatalf("status = %q, want compatible:\n%s", report.Status, out)
	}
	if report.TacticalVersion != "1.6.1" || report.APIVersion != "1.6.1" {
		t.Fatalf("version metadata missing: %+v", report)
	}
	if report.TRMMVersion == "" || report.HandbookRevision != handbook.Revision {
		t.Fatalf("build/handbook metadata missing: %+v", report)
	}
	if len(report.Probes) != 6 {
		t.Fatalf("got %d probes, want 6: %+v", len(report.Probes), report.Probes)
	}
	for _, probe := range report.Probes {
		if probe.Status != "ok" {
			t.Errorf("probe %s failed: %+v", probe.Endpoint, probe)
		}
	}
	if strings.Contains(out, "test-key") || strings.Contains(out, "http://127.0.0.1") {
		t.Fatalf("compatibility report leaked credentials or API host: %s", out)
	}
}

func TestAPICompatibilityDetectsSimulatedDrift(t *testing.T) {
	mux := http.NewServeMux()
	writeJSON := func(w http.ResponseWriter, value any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(value)
	}
	mux.HandleFunc("GET /core/version/", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, "0.0.204")
	})
	mux.HandleFunc("GET /core/dashinfo/", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, map[string]any{"trmm_version": "1.6.1"})
	})
	mux.HandleFunc("GET /agents/{$}", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, []map[string]any{{"agent_id": 123, "hostname": "HOST"}})
	})
	mux.HandleFunc("GET /clients/", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, []map[string]any{{"id": 1, "name": "CLIENT"}})
	})
	mux.HandleFunc("GET /clients/sites/", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, []map[string]any{})
	})
	mux.HandleFunc("GET /scripts/", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, []map[string]any{})
	})
	backend := httptest.NewServer(mux)
	t.Cleanup(backend.Close)

	cs := newTestSessionWithBackend(t, backend.URL, false, nil, nil)
	out := callTool(t, cs, "trmm_api_compatibility", nil)
	var report compatibilityReport
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatalf("decode drift report: %v\n%s", err, out)
	}
	if report.Status != "potential_drift" {
		t.Fatalf("status = %q, want potential_drift:\n%s", report.Status, out)
	}
	found := false
	for _, probe := range report.Probes {
		if probe.Endpoint == "/agents/" {
			found = probe.Category == "potential_drift" && strings.Contains(probe.Observed, "field \"agent_id\" expected string, observed number")
		}
	}
	if !found {
		t.Fatalf("agent schema mismatch was not identified: %+v", report.Probes)
	}
	if strings.Contains(out, "HOST") || strings.Contains(out, "CLIENT") || strings.Contains(out, "test-key") {
		t.Fatalf("drift report leaked tenant data or credentials: %s", out)
	}
}

func TestCompatibilityShapeAndErrorClassification(t *testing.T) {
	if _, err := inspectListShape(json.RawMessage(`[{"agent_id":"abc","hostname":"HOST"}]`), map[string]string{"agent_id": "string", "hostname": "string"}); err != nil {
		t.Fatalf("valid agent list rejected: %v", err)
	}
	if _, err := inspectListShape(json.RawMessage(`{"results":[]}`), map[string]string{"agent_id": "string"}); err == nil {
		t.Fatal("object envelope should not be accepted as an array")
	}
	if _, err := inspectListShape(json.RawMessage(`[{"agent_id":42,"hostname":"HOST"}]`), map[string]string{"agent_id": "string"}); err == nil || !strings.Contains(err.Error(), "observed number") {
		t.Fatalf("changed field type not detected: %v", err)
	}
	if got := aggregateCompatibilityStatus([]compatibilityProbeResult{{Category: "auth_or_permission"}, {Category: "potential_drift"}}, "1.6.1"); got != "auth_or_permission" {
		t.Fatalf("authentication failure must not be misreported as drift: %s", got)
	}
	if got := aggregateCompatibilityStatus([]compatibilityProbeResult{{Category: "potential_drift"}}, "1.6.1"); got != "potential_drift" {
		t.Fatalf("schema mismatch should be reported as potential drift: %s", got)
	}
}

func TestCompatibilityProbeErrorSanitization(t *testing.T) {
	tests := []struct {
		name       string
		apiErr     *trmm.APIError
		wantStatus string
	}{
		{name: "auth", apiErr: &trmm.APIError{Method: "GET", Path: "/agents/", Status: http.StatusUnauthorized, Message: "secret token rejected", Body: "secret-token"}, wantStatus: "auth_or_permission"},
		{name: "forbidden", apiErr: &trmm.APIError{Method: "GET", Path: "/agents/", Status: http.StatusForbidden}, wantStatus: "auth_or_permission"},
		{name: "missing route", apiErr: &trmm.APIError{Method: "GET", Path: "/agents/", Status: http.StatusNotFound}, wantStatus: "potential_drift"},
		{name: "server failure", apiErr: &trmm.APIError{Method: "GET", Path: "/agents/", Status: http.StatusServiceUnavailable}, wantStatus: "unavailable"},
		{name: "wrong host", apiErr: &trmm.APIError{Method: "GET", Path: "/agents/", Status: http.StatusOK, Message: "the server answered with HTML instead of JSON"}, wantStatus: "wrong_api_base"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			probe := failedCompatibilityProbe("/agents/", "JSON array", tt.apiErr)
			if probe.Category != tt.wantStatus {
				t.Fatalf("category = %q, want %q", probe.Category, tt.wantStatus)
			}
			encoded, err := json.Marshal(probe)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(encoded), "secret") || (tt.apiErr.Message != "" && strings.Contains(string(encoded), tt.apiErr.Message)) {
				t.Fatalf("diagnostic leaked error detail: %s", encoded)
			}
		})
	}
}

func TestTacticalMCPInitializationContract(t *testing.T) {
	cs := newTestSession(t, false, nil)
	init := cs.InitializeResult()
	if init == nil {
		t.Fatal("MCP initialize result is nil")
	}
	if init.Instructions == "" {
		t.Fatal("MCP initialize instructions are empty")
	}
	for _, want := range []string{"tactical_rmm_guide", "trmm_handbook", "trmm_server_info", "trmm_api_compatibility", "write permission onboarding", "read-only", "TRMM_ALLOW_WRITE=true", "Never enable it silently"} {
		if !strings.Contains(init.Instructions, want) {
			t.Errorf("initialize instructions missing %q", want)
		}
	}
	for _, forbidden := range []string{"go.mod", "go:embed", "Go modules", "internal/server", "source tree", "repository files", "test fixtures"} {
		if strings.Contains(strings.ToLower(init.Instructions), strings.ToLower(forbidden)) {
			t.Errorf("initialize instructions expose implementation detail %q", forbidden)
		}
	}
	if init.Capabilities == nil || init.Capabilities.Tools == nil || init.Capabilities.Resources == nil || init.Capabilities.Prompts == nil {
		t.Fatalf("server must advertise tools, resources and prompts: %+v", init.Capabilities)
	}

	tools := listToolNames(t, cs)
	for _, name := range []string{"trmm_handbook", "trmm_server_info", "trmm_api_compatibility"} {
		if _, ok := tools[name]; !ok {
			t.Errorf("tool discovery missing %q", name)
		}
	}

	prompts, err := cs.ListPrompts(context.Background(), nil)
	if err != nil {
		t.Fatalf("list prompts: %v", err)
	}
	foundPrompt := false
	for _, prompt := range prompts.Prompts {
		if prompt.Name == tacticalGuidePromptName {
			foundPrompt = true
		}
	}
	if !foundPrompt {
		t.Fatal("prompt discovery did not return tactical_rmm_guide")
	}

	resources, err := cs.ListResources(context.Background(), nil)
	if err != nil {
		t.Fatalf("list resources: %v", err)
	}
	foundIndex, foundToolMap, foundUpstream := false, false, false
	for _, resource := range resources.Resources {
		switch resource.URI {
		case handbookIndexURI:
			foundIndex = true
		case handbookToolMapURI:
			foundToolMap = true
		case handbookUpstreamAPIURI:
			foundUpstream = true
		}
	}
	if !foundIndex || !foundToolMap || !foundUpstream {
		t.Fatalf("handbook resource discovery incomplete: index=%v tool-map=%v upstream-api=%v", foundIndex, foundToolMap, foundUpstream)
	}
}

func TestEmbeddedHandbookContainsNoBuildInternals(t *testing.T) {
	for _, section := range []string{"index", "tool-map", "upstream-api"} {
		content, err := handbook.Read(section)
		if err != nil {
			t.Fatalf("read handbook section %q: %v", section, err)
		}
		lower := strings.ToLower(content)
		for _, forbidden := range []string{"go.mod", "go:embed", "go modules", "golang", "internal/server", "source tree", "source inspection", "repository files", "test fixtures", "fixture-based", "go build", "go test"} {
			if strings.Contains(lower, strings.ToLower(forbidden)) {
				t.Errorf("embedded handbook section %q contains implementation detail %q", section, forbidden)
			}
		}
	}
}
func TestTacticalGuidePrompt(t *testing.T) {
	cs := newTestSession(t, false, nil)

	found := false
	for prompt, err := range cs.Prompts(context.Background(), nil) {
		if err != nil {
			t.Fatalf("list prompts: %v", err)
		}
		if prompt.Name == tacticalGuidePromptName {
			found = true
		}
	}
	if !found {
		t.Fatal("Tactical guide prompt was not registered")
	}

	result, err := cs.GetPrompt(context.Background(), &mcp.GetPromptParams{
		Name: tacticalGuidePromptName,
		Arguments: map[string]string{
			"task":   "Inspect disk capacity and explain risks",
			"target": testAgentName,
			"depth":  "thorough",
		},
	})
	if err != nil {
		t.Fatalf("get Tactical guide prompt: %v", err)
	}
	if len(result.Messages) != 1 {
		t.Fatalf("expected one prompt message, got %d", len(result.Messages))
	}
	text, ok := result.Messages[0].Content.(*mcp.TextContent)
	if !ok {
		t.Fatalf("expected text prompt content, got %T", result.Messages[0].Content)
	}
	for _, want := range []string{
		"Inspect disk capacity and explain risks",
		"Requested target: \"" + testAgentName + "\"",
		"trmm_server_info",
		"trmm_get_agent",
		"AGENT INVENTORY RESPONSE CONTRACT",
		"Identity and status; Hardware; Storage; Network; Session and freshness; Monitoring and maintenance",
		"Never present example values or previously observed data as current live facts",
		"Do not use handbook examples, prior observations or remembered machine details",
		"does not currently provide script-library create/update/delete tools",
		"report the sanitized findings to the trmm-mcp project maintainer",
		"Officially documented examples not yet exposed as trmm-mcp tools",
		"Use project_info, release_latest, release_history, release_notes and update_check",
		"Do not claim a fix is present without release/build evidence",
		"prepare a concise copy-ready issue report",
		"Perform relevant cross-checks",
	} {
		if !strings.Contains(text.Text, want) {
			t.Errorf("prompt missing %q", want)
		}
	}
	for _, forbidden := range []string{"go.mod", "go:embed", "Go modules", "Golang", "internal/server", "source tree", "repository", "test fixtures", "go build", "go test"} {
		if strings.Contains(strings.ToLower(text.Text), strings.ToLower(forbidden)) {
			t.Errorf("AI-facing prompt exposes implementation detail %q", forbidden)
		}
	}
	if strings.Contains(text.Text, "%!s(MISSING)") {
		t.Fatalf("prompt contains a formatting error: %s", text.Text)
	}

	if _, err := cs.GetPrompt(context.Background(), &mcp.GetPromptParams{
		Name:      tacticalGuidePromptName,
		Arguments: map[string]string{"depth": "reckless"},
	}); err == nil {
		t.Fatal("invalid depth should be rejected")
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
	for _, want := range []string{testAgentName, "ONLINE", testAgentName2, "OFFLINE", "maint", "1 failing", testAgentID} {
		if !strings.Contains(out, want) {
			t.Fatalf("output missing %q:\n%s", want, out)
		}
	}

	filtered := callTool(t, cs, "trmm_list_agents", map[string]any{"client": "remote"})
	if !strings.Contains(filtered, testAgentName2) || strings.Contains(filtered, testAgentName) {
		t.Fatalf("client filter failed:\n%s", filtered)
	}

	search := callTool(t, cs, "trmm_list_agents", map[string]any{"search": "server 2022"})
	if !strings.Contains(search, testAgentName) || strings.Contains(search, testAgentName2) {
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
	out := callTool(t, cs, "trmm_get_agent", map[string]any{"agent": strings.ToLower(testAgentName)})
	for _, want := range []string{"Hostname:", testAgentName, "Agent ID:", testAgentID, "Uptime:", "C: 30 GB free of 100 GB", "1 total"} {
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
	if !strings.Contains(msg, testAgentName) {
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

func TestMutatingToolRejectsPartialHostname(t *testing.T) {
	cs := newTestSession(t, true, nil)
	msg := callToolExpectError(t, cs, "trmm_run_command", map[string]any{
		"agent": "SERVER", "command": "whoami", "shell": "cmd", "timeout": 30,
	})
	if !strings.Contains(msg, "exact hostname") {
		t.Fatalf("expected partial target rejection, got %q", msg)
	}
}

func TestMutatingToolRequiresPerCallConfirmation(t *testing.T) {
	tests := []struct {
		name               string
		handler            func(context.Context, *mcp.ElicitRequest) (*mcp.ElicitResult, error)
		wantErrorSubstring string
	}{
		{
			name: "declined",
			handler: func(context.Context, *mcp.ElicitRequest) (*mcp.ElicitResult, error) {
				return &mcp.ElicitResult{Action: "decline"}, nil
			},
			wantErrorSubstring: "not approved",
		},
		{
			name:               "client does not support elicitation",
			wantErrorSubstring: "elicitation",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			backend := fakeRMM(t)
			cs := newTestSessionWithBackendAndElicitation(t, backend.URL, true, nil, nil, tt.handler)
			msg := callToolExpectError(t, cs, "trmm_run_command", map[string]any{
				"agent": testAgentName, "command": "whoami", "shell": "cmd", "timeout": 30,
			})
			if !strings.Contains(strings.ToLower(msg), strings.ToLower(tt.wantErrorSubstring)) {
				t.Fatalf("expected error containing %q, got %q", tt.wantErrorSubstring, msg)
			}
		})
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
	if _, ok := tools["trmm_handbook"]; ok {
		t.Fatal("standalone server must not register Tactical handbook tools")
	}
	for prompt, err := range cs.Prompts(context.Background(), nil) {
		if err != nil {
			t.Fatalf("list standalone prompts: %v", err)
		}
		if prompt.Name == tacticalGuidePromptName {
			t.Fatal("standalone server must not register Tactical prompts")
		}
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
		{TagName: "v0.1.0", Name: "Stable", Body: "Stable notes\n\nFixed: Tactical RMM API compatibility for agent inventory field types.", HTMLURL: "https://example.test/stable"},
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
	if !strings.Contains(notes, "Stable notes") || !strings.Contains(notes, "Tactical RMM API compatibility for agent inventory field types") {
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
	if checkInfo["updater_activation_platform_capability_only"] != true || checkInfo["updater_activation_current_installation_detected"] != false {
		t.Fatalf("update_check must distinguish platform support from current installation detection: %s", check)
	}
	if checkInfo["updater_activation_current_installation_supported"] != nil {
		t.Fatalf("update_check must report current-install activation support as unknown: %s", check)
	}
	if !strings.Contains(check, "\"update_available\": true") || !strings.Contains(check, "\"latest_version\": \"0.1.0\"") {
		t.Fatalf("update_check failed to identify newer stable version: %s", check)
	}
}
