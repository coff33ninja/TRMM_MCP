package jsonc

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestParseAndDecodeCommentsAndTrailingCommas(t *testing.T) {
	input := []byte("{\n  // keep this comment\n  \"mcp\": { \"servers\": { \"existing\": {\"command\":\"x\",}, }, },\n  \"url\": \"https://example.test/a//b\",\n}\n")
	var value map[string]any
	if err := Decode(input, &value); err != nil {
		t.Fatal(err)
	}
	if value["url"] != "https://example.test/a//b" {
		t.Fatalf("URL comment-like text changed: %#v", value["url"])
	}
	if _, err := Parse(input); err != nil {
		t.Fatal(err)
	}
}

func TestSetMemberPreservesExistingJSONCBytes(t *testing.T) {
	input := []byte("{\n  // user comment must remain byte-for-byte\n  \"mcp\": {\n    \"servers\": {\n      // another comment\n      \"other\": {\"type\":\"stdio\", \"command\":\"other\"},\n    },\n  },\n}\n")
	value := []byte("{\"type\":\"stdio\",\"command\":\"trmm-mcp\",\"args\":[\"-standalone\"]}")
	updated, changed, err := SetMember(input, []string{"mcp", "servers"}, "trmm-mcp", value)
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatal("expected a change")
	}
	for _, fragment := range []string{"// user comment must remain byte-for-byte", "// another comment", "\"other\": {\"type\":\"stdio\", \"command\":\"other\"}"} {
		if !bytes.Contains(updated, []byte(fragment)) {
			t.Fatalf("existing content was not preserved: %s", fragment)
		}
	}
	raw, ok, err := Member(updated, []string{"mcp", "servers"}, "trmm-mcp")
	if err != nil || !ok {
		t.Fatalf("new member missing: ok=%v err=%v", ok, err)
	}
	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got["command"] != "trmm-mcp" {
		t.Fatalf("wrong member: %#v", got)
	}
	if _, err := Parse(updated); err != nil {
		t.Fatalf("updated JSONC invalid: %v\n%s", err, updated)
	}
}

func TestSetMemberCreatesMissingNestedObjects(t *testing.T) {
	input := []byte("{\n  // preserve root comment\n  \"editor.fontSize\": 14,\n}\n")
	updated, changed, err := SetMember(input, []string{"mcp", "servers"}, "trmm-mcp", []byte("{\"command\":\"trmm-mcp\"}"))
	if err != nil || !changed {
		t.Fatalf("changed=%v err=%v", changed, err)
	}
	for _, fragment := range []string{"\"mcp\"", "\"servers\"", "\"trmm-mcp\"", "// preserve root comment", "\"editor.fontSize\": 14"} {
		if !strings.Contains(string(updated), fragment) {
			t.Fatalf("missing %q in %s", fragment, updated)
		}
	}
	if _, err := Parse(updated); err != nil {
		t.Fatalf("updated JSONC invalid: %v\n%s", err, updated)
	}
}

func TestRejectDuplicateKeysAndMalformedComments(t *testing.T) {
	for _, input := range []string{"{\"a\":1,\"a\":2}", "{\"a\":1 /* unterminated}", "{\"a\":}", "{\"a\":1} {\"b\":2}"} {
		if _, err := Parse([]byte(input)); err == nil {
			t.Errorf("expected parse error for %q", input)
		}
	}
}

func TestUTF8BOMIsAcceptedAndPreservedByEdits(t *testing.T) {
	input := append([]byte{0xef, 0xbb, 0xbf}, []byte("{\n  // comment\n  \"mcp\": {\"servers\": {},},\n}\n")...)
	updated, changed, err := SetMember(input, []string{"mcp", "servers"}, "trmm-mcp", []byte("{\"command\":\"trmm-mcp\"}"))
	if err != nil || !changed {
		t.Fatalf("changed=%v err=%v", changed, err)
	}
	if !bytes.HasPrefix(updated, []byte{0xef, 0xbb, 0xbf}) {
		t.Fatal("UTF-8 BOM was not preserved")
	}
	var value map[string]any
	if err := Decode(updated, &value); err != nil {
		t.Fatal(err)
	}
}
