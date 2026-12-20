package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestFunctionsToolsStandaloneChatCompletions(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := runFunctions([]string{"tools", "--standalone", "--format", "chat-completions"}, strings.NewReader(""), &stdout, &stderr)
	if err != nil {
		t.Fatalf("runFunctions: %v; stderr=%s", err, stderr.String())
	}
	var tools []map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &tools); err != nil {
		t.Fatalf("invalid JSON output: %v; output=%s", err, stdout.String())
	}
	if len(tools) == 0 {
		t.Fatal("expected standalone project/release tools")
	}
	for _, tool := range tools {
		if tool["type"] != "function" || tool["function"] == nil {
			t.Fatalf("tool is not Chat Completions shape: %#v", tool)
		}
	}
}

func TestFunctionsToolsStandaloneResponses(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := runFunctions([]string{"tools", "--standalone", "--format", "responses"}, strings.NewReader(""), &stdout, &stderr)
	if err != nil {
		t.Fatalf("runFunctions: %v; stderr=%s", err, stderr.String())
	}
	var tools []map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &tools); err != nil {
		t.Fatalf("invalid JSON output: %v; output=%s", err, stdout.String())
	}
	if len(tools) == 0 {
		t.Fatal("expected standalone project/release tools")
	}
	for _, tool := range tools {
		if tool["type"] != "function" || tool["name"] == nil || tool["parameters"] == nil {
			t.Fatalf("tool is not Responses API shape: %#v", tool)
		}
	}
}

func TestFunctionsCallRejectsUnknownFunction(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := runFunctions([]string{"call", "--standalone", "--name", "not_a_function"}, strings.NewReader("{}\n"), &stdout, &stderr)
	if err == nil || !strings.Contains(err.Error(), "not exported") {
		t.Fatalf("expected unknown function error, got %v", err)
	}
	if stdout.Len() != 0 {
		t.Fatalf("unexpected stdout for failed call: %s", stdout.String())
	}
}

func TestTerminalApprovalRequiresExactApprovalWord(t *testing.T) {
	request := &mcp.ElicitRequest{Params: &mcp.ElicitParams{
		Mode: "form", Message: "Confirm exact operation",
		RequestedSchema: map[string]any{"type": "object"},
	}}
	for _, test := range []struct {
		answer string
		action string
	}{
		{answer: "approve\n", action: "accept"},
		{answer: "yes\n", action: "decline"},
		{answer: "APPROVE\n", action: "decline"},
	} {
		var stderr bytes.Buffer
		result, err := terminalApproval(bufio.NewReader(strings.NewReader(test.answer)), &stderr)(t.Context(), request)
		if err != nil {
			t.Fatalf("approval callback: %v", err)
		}
		if result.Action != test.action {
			t.Fatalf("answer %q produced action %q, want %q", test.answer, result.Action, test.action)
		}
		if !strings.Contains(stderr.String(), request.Params.Message) {
			t.Fatalf("approval prompt omitted exact server message: %s", stderr.String())
		}
		if test.action == "accept" && result.Content["approved"] != true {
			t.Fatalf("approval response missing affirmative field: %#v", result.Content)
		}
	}
}
func TestFunctionsCallReturnsStructuredFunctionResult(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := runFunctions([]string{"call", "--standalone", "--name", "project_info"}, strings.NewReader("{}\n"), &stdout, &stderr)
	if err != nil {
		t.Fatalf("runFunctions: %v; stderr=%s", err, stderr.String())
	}
	var result struct {
		Output  string `json:"output"`
		IsError bool   `json:"is_error"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		t.Fatalf("invalid function result JSON: %v; output=%s", err, stdout.String())
	}
	if result.Output == "" || result.IsError {
		t.Fatalf("unexpected function result: %#v", result)
	}
	if !strings.Contains(result.Output, "Agent Systems Bridge") {
		t.Fatalf("project_info output missing project identity: %s", result.Output)
	}
}
