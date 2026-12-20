package configedit

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
)

type Registration struct {
	Command string            `json:"command"`
	Args    []string          `json:"args"`
	Env     map[string]string `json:"env,omitempty"`
}

type Inspection struct {
	Path          string        `json:"path"`
	Exists        bool          `json:"exists"`
	ValidJSON     bool          `json:"valid_json"`
	ConflictCheck string        `json:"conflict_check"`
	Status        string        `json:"status"`
	Registration  *Registration `json:"registration,omitempty"`
	Reason        string        `json:"reason,omitempty"`
}

func Inspect(path, name, command string, args []string) Inspection {
	return InspectWithEnv(path, name, command, args, nil)
}

func InspectWithEnv(path, name, command string, args []string, env map[string]string) Inspection {
	result := Inspection{Path: path, ConflictCheck: "performed", Status: "not-present"}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		result.Reason = "configuration file does not exist; a future apply would create it"
		return result
	}
	if err != nil {
		result.ConflictCheck, result.Status, result.Reason = "failed", "unreadable", err.Error()
		return result
	}
	result.Exists = true
	data = trimUTF8BOM(data)
	if err := rejectDuplicateKeys(data); err != nil {
		result.ConflictCheck, result.Status, result.Reason = "failed", "invalid-config", err.Error()
		return result
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(data, &root); err != nil || root == nil {
		result.ConflictCheck, result.Status = "failed", "invalid-config"
		if err == nil {
			err = fmt.Errorf("top-level JSON value must be an object")
		}
		result.Reason = err.Error()
		return result
	}
	result.ValidJSON = true
	var servers map[string]json.RawMessage
	if raw, ok := root["mcpServers"]; ok {
		if err := json.Unmarshal(raw, &servers); err != nil || servers == nil {
			result.ConflictCheck, result.Status = "failed", "invalid-config"
			result.Reason = "mcpServers must be a JSON object"
			return result
		}
	}
	raw, exists := servers[name]
	if !exists {
		result.Reason = "server name is not present in mcpServers"
		return result
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
		result.Status, result.Reason = "conflict", "existing entry has unsupported fields or is not a stdio registration"
		return result
	}
	if _, ok := fields["command"]; !ok {
		result.Status, result.Reason = "conflict", "existing entry has no command field"
		return result
	}
	if _, ok := fields["args"]; !ok {
		result.Status, result.Reason = "conflict", "existing entry has no args field"
		return result
	}
	for key := range fields {
		if key != "command" && key != "args" && key != "type" && key != "env" {
			result.Status, result.Reason = "conflict", "existing entry has unsupported fields"
			return result
		}
	}
	if rawType, ok := fields["type"]; ok {
		var transport string
		if json.Unmarshal(rawType, &transport) != nil || transport != "stdio" {
			result.Status, result.Reason = "conflict", "existing entry has a non-stdio transport"
			return result
		}
	}
	var current Registration
	if err := json.Unmarshal(raw, &current); err != nil {
		result.Status, result.Reason = "conflict", "existing entry is not a supported stdio registration"
		return result
	}
	result.Registration = &current
	if current.Command == command && equalStrings(current.Args, args) && equalEnv(current.Env, env) {
		result.Status, result.Reason = "already-managed", "an identical registration already exists"
		return result
	}
	result.Status, result.Reason = "conflict", "the server name exists with a different command, arguments or environment; it will not be overwritten"
	return result
}

func equalEnv(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for key, value := range a {
		if b[key] != value {
			return false
		}
	}
	return true
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// ValidateJSONDocument rejects malformed JSON and duplicate object keys.
func ValidateJSONDocument(data []byte) error { return rejectDuplicateKeys(trimUTF8BOM(data)) }

func trimUTF8BOM(data []byte) []byte {
	if bytes.HasPrefix(data, []byte{0xef, 0xbb, 0xbf}) {
		return data[3:]
	}
	return data
}

func rejectDuplicateKeys(data []byte) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if err := walkValue(dec); err != nil {
		return err
	}
	if _, err := dec.Token(); err != io.EOF {
		if err == nil {
			return fmt.Errorf("unexpected trailing JSON value")
		}
		return fmt.Errorf("trailing JSON data: %w", err)
	}
	return nil
}

func walkValue(dec *json.Decoder) error {
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	delim, ok := tok.(json.Delim)
	if !ok {
		return nil
	}
	switch delim {
	case '{':
		seen := map[string]bool{}
		for dec.More() {
			keyToken, err := dec.Token()
			if err != nil {
				return err
			}
			key, ok := keyToken.(string)
			if !ok {
				return fmt.Errorf("JSON object key is not a string")
			}
			if seen[key] {
				return fmt.Errorf("duplicate JSON key %q", key)
			}
			seen[key] = true
			if err := walkValue(dec); err != nil {
				return err
			}
		}
		_, err = dec.Token()
		return err
	case '[':
		for dec.More() {
			if err := walkValue(dec); err != nil {
				return err
			}
		}
		_, err = dec.Token()
		return err
	default:
		return fmt.Errorf("unexpected JSON delimiter %q", delim)
	}
}
