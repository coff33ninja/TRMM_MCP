package server

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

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
			"target": "KUSANAGI",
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
	if !ok || !strings.Contains(promptText.Text, "KUSANAGI") || !strings.Contains(promptText.Text, "UPSTREAM API REFERENCE") {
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

// TestLiveCommand runs a harmless command on a reachable agent. It changes
// nothing on the machine but exercises the write path end to end.
//
//	$env:TRMM_LIVE_WRITE=1  (in addition to TRMM_LIVE and TRMM_LIVE_BIN)
func TestLiveCommand(t *testing.T) {
	if os.Getenv("TRMM_LIVE_WRITE") == "" {
		t.Skip("set TRMM_LIVE_WRITE=1 to run a command on the configured instance")
	}
	ctx, cs, logs := liveSession(t)

	host := firstReachableAgent(t, ctx, cs, logs, agentHostnames(t, ctx, cs, logs))
	if host == "" {
		t.Skip("no agent answered live queries")
	}

	out := liveCall(t, ctx, cs, logs, "trmm_run_command", map[string]any{
		"agent": host, "command": "hostname", "shell": "cmd", "timeout": 20,
	})
	t.Logf("run_command on %s:\n%s", host, out)
	if !strings.Contains(out, "--- stdout ---") {
		t.Fatalf("command output was not rendered:\n%s", out)
	}

	// A read-only built-in script proves the script path, including name
	// resolution and the wait-for-output mode.
	scripts := liveCall(t, ctx, cs, logs, "trmm_list_scripts", map[string]any{"search": "Monitor - Get Info", "limit": 1})
	if strings.Contains(scripts, "Monitor - Get Info") {
		scriptOut := liveCall(t, ctx, cs, logs, "trmm_run_script", map[string]any{
			"agent": host, "script": "Monitor - Get Info", "timeout": 95,
		})
		t.Logf("run_script on %s:\n%s", host, clip(scriptOut, 800))
		if !strings.Contains(scriptOut, "Script \"Monitor - Get Info\"") {
			t.Fatalf("script output was not rendered:\n%s", scriptOut)
		}
	} else {
		t.Log("script 'Monitor - Get Info' not present, skipping run_script")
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
