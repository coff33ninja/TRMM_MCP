package server

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const livePromptTarget = "EXAMPLE-HOST"

type liveWriteOptions struct {
	agentID string
	script  string
}

func parseLiveWriteOptions(agentID, script string) (liveWriteOptions, error) {
	agentID = strings.TrimSpace(agentID)
	if len(agentID) != 43 || !looksLikeAgentID(agentID) {
		return liveWriteOptions{}, errors.New("TRMM_LIVE_AGENT_ID must be a full 43-character agent ID")
	}
	return liveWriteOptions{agentID: agentID, script: strings.TrimSpace(script)}, nil
}

// liveSession starts the real binary against the instance named in
// trmm-mcp.toml. It is skipped unless TRMM_LIVE=1 and TRMM_LIVE_BIN are set, so
// normal builds stay offline and credential-free.
func liveSession(t *testing.T) (context.Context, *mcp.ClientSession, *strings.Builder) {
	t.Helper()
	if os.Getenv("TRMM_LIVE") == "" {
		t.Skip("set TRMM_LIVE=1 to test against the configured Tactical RMM instance")
	}
	bin := os.Getenv("TRMM_LIVE_BIN")
	if bin == "" {
		t.Skip("set TRMM_LIVE_BIN to the built trmm-mcp executable")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	t.Cleanup(cancel)

	cmd := exec.Command(bin)
	cmd.Dir = "../.."
	logs := &strings.Builder{}
	cmd.Stderr = logs

	client := mcp.NewClient(&mcp.Implementation{Name: "live-test", Version: "0.0.1"}, nil)
	cs, err := client.Connect(ctx, &mcp.CommandTransport{Command: cmd}, nil)
	if err != nil {
		t.Fatalf("connect: %v (stderr: %s)", err, logs.String())
	}
	t.Cleanup(func() { _ = cs.Close() })

	tools, err := cs.ListTools(ctx, nil)
	if err != nil {
		t.Fatalf("list tools: %v", err)
	}
	if len(tools.Tools) < 20 {
		t.Fatalf("only %d tools registered", len(tools.Tools))
	}
	return ctx, cs, logs
}

func liveCall(t *testing.T, ctx context.Context, cs *mcp.ClientSession, logs *strings.Builder, name string, args map[string]any) string {
	t.Helper()
	res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v (stderr: %s)", name, err, logs.String())
	}
	var b strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			b.WriteString(tc.Text)
		}
	}
	if res.IsError {
		t.Fatalf("%s returned an error: %s", name, b.String())
	}
	return b.String()
}

func TestParseLiveWriteOptions(t *testing.T) {
	validID := strings.Repeat("a", 43)
	tests := []struct {
		name        string
		agentID     string
		script      string
		wantAgentID string
		wantScript  string
		wantErr     bool
	}{
		{
			name:        "trims agent ID and optional script",
			agentID:     " " + validID + " ",
			script:      " Get-Info ",
			wantAgentID: validID,
			wantScript:  "Get-Info",
		},
		{
			name:        "script is optional",
			agentID:     validID,
			wantAgentID: validID,
		},
		{name: "rejects empty agent ID", wantErr: true},
		{name: "rejects hostname", agentID: "EXAMPLE-HOST", wantErr: true},
		{name: "rejects partial agent ID", agentID: strings.Repeat("a", 42), wantErr: true},
		{
			name:    "rejects invalid agent ID characters",
			agentID: strings.Repeat("a", 42) + "-",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseLiveWriteOptions(tt.agentID, tt.script)
			if (err != nil) != tt.wantErr {
				t.Fatalf("parseLiveWriteOptions() error = %v, wantErr %v", err, tt.wantErr)
			}
			if err != nil {
				return
			}
			if got.agentID != tt.wantAgentID {
				t.Errorf("agentID = %q, want %q", got.agentID, tt.wantAgentID)
			}
			if got.script != tt.wantScript {
				t.Errorf("script = %q, want %q", got.script, tt.wantScript)
			}
		})
	}
}

// TestLiveInstance reads every read tool against the live instance.
//
//	$env:TRMM_LIVE=1; $env:TRMM_LIVE_BIN="...\trmm-mcp.exe"; go test ./internal/server -run TestLiveInstance -v
func TestLiveInstance(t *testing.T) {
	ctx, cs, logs := liveSession(t)
	call := func(name string, args map[string]any) string {
		t.Helper()
		return liveCall(t, ctx, cs, logs, name, args)
	}

	info := call("trmm_server_info", nil)
	t.Logf("server info:\n%s", info)
	if strings.Contains(info, "warning:") {
		t.Errorf("server info reported a warning:\n%s", info)
	}

	compatibility := call("trmm_api_compatibility", nil)
	t.Logf("API compatibility:\n%s", compatibility)

	prompt, err := cs.GetPrompt(ctx, &mcp.GetPromptParams{
		Name: tacticalGuidePromptName,
		Arguments: map[string]string{
			"task":   "Inspect the live instance and explain current health",
			"target": livePromptTarget,
			"depth":  "brief",
		},
	})
	if err != nil {
		t.Fatalf("get Tactical guide prompt from live stdio server: %v", err)
	}
	if len(prompt.Messages) != 1 {
		t.Fatalf("live Tactical guide prompt returned %d messages", len(prompt.Messages))
	}
	promptText, ok := prompt.Messages[0].Content.(*mcp.TextContent)
	if !ok || !strings.Contains(promptText.Text, livePromptTarget) || !strings.Contains(promptText.Text, "UPSTREAM API REFERENCE") {
		t.Fatalf("live Tactical guide prompt is incomplete: %+v", prompt.Messages)
	}

	handbook, err := cs.ReadResource(ctx, &mcp.ReadResourceParams{URI: handbookUpstreamAPIURI})
	if err != nil || len(handbook.Contents) != 1 || !strings.Contains(handbook.Contents[0].Text, "Swagger and beta API") {
		t.Fatalf("read embedded upstream API resource from live stdio server: result=%+v err=%v", handbook, err)
	}

	agents := call("trmm_list_agents", map[string]any{"limit": 5})
	t.Logf("agents:\n%s", agents)
	if strings.Contains(agents, "no agent") || strings.TrimSpace(agents) == "" {
		t.Fatalf("unexpected agent listing:\n%s", agents)
	}

	fleet := []struct {
		name string
		args map[string]any
	}{
		{"trmm_list_clients", nil},
		{"trmm_list_sites", nil},
		{"trmm_list_scripts", map[string]any{"limit": 3}},
		{"trmm_get_script", map[string]any{"script": "Monitor - Get Info"}},
		{"trmm_list_tasks", nil},
		{"trmm_pending_actions", nil},
		{"trmm_audit_log", nil},
		{"trmm_list_alerts", nil},
		{"trmm_api_get", map[string]any{"path": "/automation/policies/", "limit": 400}},
	}
	for _, c := range fleet {
		t.Logf("%s:\n%s", c.name, clip(call(c.name, c.args), 1200))
	}

	host := firstReachableAgent(t, ctx, cs, logs, agentHostnames(t, ctx, cs, logs))
	if host == "" {
		t.Log("no agent answered live queries; skipping per-agent tools")
		return
	}
	t.Logf("agent %s:\n%s", host, call("trmm_get_agent", map[string]any{"agent": host}))

	agentCalls := []struct {
		name string
		args map[string]any
	}{
		{"trmm_agent_checks", map[string]any{"agent": host}},
		{"trmm_agent_history", map[string]any{"agent": host, "limit": 5}},
		{"trmm_agent_processes", map[string]any{"agent": host, "limit": 5}},
		{"trmm_agent_services", map[string]any{"agent": host, "limit": 5}},
		{"trmm_agent_software", map[string]any{"agent": host, "limit": 5}},
		{"trmm_agent_updates", map[string]any{"agent": host, "limit": 5}},
		{"trmm_agent_eventlog", map[string]any{"agent": host, "days": 1, "limit": 5}},
	}
	for _, c := range agentCalls {
		t.Logf("%s:\n%s", c.name, clip(call(c.name, c.args), 1500))
	}
}

// TestLiveCommand runs a read-only command on an explicitly selected agent.
// It requires a full agent ID; a library script is separately opt-in.
//
// Set TRMM_LIVE_WRITE=1 and TRMM_LIVE_AGENT_ID, in addition to TRMM_LIVE and
// TRMM_LIVE_BIN. Set TRMM_LIVE_SCRIPT only after reviewing that script's body.
func TestLiveCommand(t *testing.T) {
	if os.Getenv("TRMM_LIVE_WRITE") != "1" {
		t.Skip("set TRMM_LIVE_WRITE=1 to run the explicit-target command test")
	}
	options, err := parseLiveWriteOptions(os.Getenv("TRMM_LIVE_AGENT_ID"), os.Getenv("TRMM_LIVE_SCRIPT"))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cs, logs := liveSession(t)

	out := liveCall(t, ctx, cs, logs, "trmm_run_command", map[string]any{
		"agent": options.agentID, "command": "hostname", "shell": "cmd", "timeout": 20,
	})
	t.Logf("run_command:\n%s", out)
	if !strings.Contains(out, "--- stdout ---") {
		t.Fatalf("command output was not rendered:\n%s", out)
	}

	if options.script == "" {
		t.Log("TRMM_LIVE_SCRIPT not set; skipping optional library script execution")
		return
	}
	scriptOut := liveCall(t, ctx, cs, logs, "trmm_run_script", map[string]any{
		"agent": options.agentID, "script": options.script, "timeout": 95,
	})
	t.Logf("run_script:\n%s", clip(scriptOut, 800))
	if !strings.Contains(scriptOut, "Script \""+options.script+"\"") {
		t.Fatalf("script output was not rendered:\n%s", scriptOut)
	}
}

// agentHostnames reads hostnames from trmm_list_agents so the test does not
// hardcode a machine name.
func agentHostnames(t *testing.T, ctx context.Context, cs *mcp.ClientSession, logs *strings.Builder) []string {
	t.Helper()
	res, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name:      "trmm_list_agents",
		Arguments: map[string]any{"limit": 10},
	})
	if err != nil || res.IsError {
		return nil
	}
	var out []string
	for _, c := range res.Content {
		tc, ok := c.(*mcp.TextContent)
		if !ok {
			continue
		}
		for _, line := range strings.Split(tc.Text, "\n") {
			fields := strings.Fields(line)
			if len(fields) > 2 && (fields[1] == "ONLINE" || fields[1] == "OFFLINE" || fields[1] == "OVERDUE") {
				out = append(out, fields[0])
			}
		}
	}
	return out
}

// firstReachableAgent returns the first hostname whose agent answers a live
// query (processes), since some agents show online while NATS is down.
func firstReachableAgent(t *testing.T, ctx context.Context, cs *mcp.ClientSession, logs *strings.Builder, hostnames []string) string {
	t.Helper()
	for _, host := range hostnames {
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{
			Name:      "trmm_agent_processes",
			Arguments: map[string]any{"agent": host, "limit": 3},
		})
		if err != nil {
			t.Fatalf("agent_processes: %v (stderr: %s)", err, logs.String())
		}
		text := ""
		for _, c := range res.Content {
			if tc, ok := c.(*mcp.TextContent); ok {
				text += tc.Text
			}
		}
		if res.IsError {
			t.Logf("processes on %s unavailable: %s", host, oneLine(text))
			continue
		}
		return host
	}
	return ""
}
