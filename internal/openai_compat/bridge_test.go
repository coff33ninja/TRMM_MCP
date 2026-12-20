package openai_compat

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func testServer() *mcp.Server {
	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	srv.AddTool(&mcp.Tool{Name: "read_status", Description: "Read status", InputSchema: map[string]any{"type": "object", "properties": map[string]any{"agent": map[string]any{"type": "string"}}, "required": []string{"agent"}}, Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true}}, func(_ context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var args map[string]string
		if err := json.Unmarshal(req.Params.Arguments, &args); err != nil {
			return nil, err
		}
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "status:" + args["agent"]}}}, nil
	})
	srv.AddTool(&mcp.Tool{Name: "write_status", Description: "Change status", InputSchema: map[string]any{"type": "object", "properties": map[string]any{}}, Annotations: &mcp.ToolAnnotations{ReadOnlyHint: false, DestructiveHint: boolPointer(true)}}, func(_ context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		if req.Params.RequestState == "" {
			return &mcp.CallToolResult{InputRequests: mcp.InputRequestMap{"confirm": &mcp.ElicitParams{Mode: "form", Message: "Confirm exact test action", RequestedSchema: map[string]any{"type": "object", "properties": map[string]any{"confirm": map[string]any{"type": "boolean"}}, "required": []string{"confirm"}}}}, RequestState: "signed-test-state"}, nil
		}
		response, ok := req.Params.InputResponses["confirm"].(*mcp.ElicitResult)
		if !ok || response.Action != "accept" || response.Content["confirm"] != true {
			return nil, fmt.Errorf("not approved")
		}
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "changed"}}}, nil
	})
	return srv
}

func boolPointer(value bool) *bool { return &value }

func TestBridgeExportsOpenAIChatAndResponsesFunctionShapes(t *testing.T) {
	bridge, err := New(context.Background(), testServer(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer bridge.Close()
	tools := bridge.Tools()
	if len(tools) != 1 || tools[0].Function.Name != "read_status" || !tools[0].ReadOnly {
		t.Fatalf("unexpected exported tools: %#v", tools)
	}
	var encoded map[string]any
	data, err := json.Marshal(tools[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &encoded); err != nil {
		t.Fatal(err)
	}
	if encoded["type"] != "function" || encoded["function"] == nil {
		t.Fatalf("not Chat Completions function format: %s", data)
	}
	responses := bridge.ResponsesTools()
	if len(responses) != 1 || responses[0].Type != "function" || responses[0].Name != "read_status" || !responses[0].ReadOnly {
		t.Fatalf("not Responses API function format: %#v", responses)
	}
}

func TestBridgeDispatchesFunctionCallThroughMCP(t *testing.T) {
	bridge, err := New(context.Background(), testServer(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer bridge.Close()
	result, err := bridge.Call(context.Background(), "read_status", json.RawMessage(`{"agent":"KUSANAGI"}`))
	if err != nil {
		t.Fatal(err)
	}
	if result.Output != "status:KUSANAGI" || result.IsError {
		t.Fatalf("unexpected function result: %#v", result)
	}
}

func TestBridgeHidesWriteFunctionsWithoutApprovalHandler(t *testing.T) {
	bridge, err := New(context.Background(), testServer(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer bridge.Close()
	if _, err := bridge.Call(context.Background(), "write_status", json.RawMessage(`{}`)); err == nil {
		t.Fatal("write function must not be exposed without approval support")
	}
}

func TestBridgeRequiresApprovalHandlerForWriteFunctions(t *testing.T) {
	approved := false
	bridge, err := New(context.Background(), testServer(), func(_ context.Context, request *mcp.ElicitRequest) (*mcp.ElicitResult, error) {
		if request.Params.Message != "Confirm exact test action" {
			t.Fatalf("approval request changed: %#v", request.Params)
		}
		approved = true
		return &mcp.ElicitResult{Action: "accept", Content: map[string]any{"confirm": true}}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	defer bridge.Close()
	var write Tool
	for _, tool := range bridge.Tools() {
		if tool.Function.Name == "write_status" {
			write = tool
		}
	}
	if write.Function.Name == "" || !write.RequiresConfirmation || !write.Destructive {
		t.Fatalf("write safety metadata missing: %#v", write)
	}
	result, err := bridge.Call(context.Background(), "write_status", json.RawMessage(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	if !approved || result.Output != "changed" {
		t.Fatalf("approval was not honored: approved=%v result=%#v", approved, result)
	}
}

func TestBridgeRejectsInvalidArgumentsAndUnknownFunctions(t *testing.T) {
	bridge, err := New(context.Background(), testServer(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer bridge.Close()
	if _, err := bridge.Call(context.Background(), "read_status", json.RawMessage(`[]`)); err == nil {
		t.Fatal("array arguments must be rejected")
	}
	if _, err := bridge.Call(context.Background(), "not_exported", json.RawMessage(`{}`)); err == nil {
		t.Fatal("unknown function must be rejected")
	}
}
func TestBridgeRejectsTrailingFunctionArgumentData(t *testing.T) {
	bridge, err := New(context.Background(), testServer(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer bridge.Close()
	if _, err := bridge.Call(context.Background(), "read_status", json.RawMessage(`{"agent":"KUSANAGI"} {}`)); err == nil {
		t.Fatal("trailing JSON value must be rejected")
	}
	if _, err := bridge.Call(context.Background(), "read_status", json.RawMessage(`{"agent":"KUSANAGI"} trailing`)); err == nil {
		t.Fatal("trailing non-JSON data must be rejected")
	}
}
