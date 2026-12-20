package cliadapter

import "testing"

func TestRegistryDeclaresStagedStrategiesAndGates(t *testing.T) {
	for _, id := range []string{"claude-code", "codex-cli", "opencode", "gemini-cli"} {
		d, ok := Lookup(id)
		if !ok {
			t.Fatalf("missing adapter %q", id)
		}
		if d.Strategy != "native-cli-staged" || d.StageEnvironment == "" || d.StageConfigName == "" {
			t.Errorf("incomplete staging metadata: %#v", d)
		}
		if d.ApplyEnabled && (d.MinimumVersion == "" || d.MaximumVersion == "") {
			t.Errorf("enabled adapter %s has no tested version range", id)
		}
		if !d.ApplyEnabled && (d.MinimumVersion != "" || d.MaximumVersion != "") {
			t.Errorf("preview adapter %s must not claim a tested version range", id)
		}
	}
	if !Supported("claude-code") || !Supported("codex-cli") {
		t.Fatal("tested adapters must be enabled")
	}
	if !Supported("opencode") || !Supported("gemini-cli") {
		t.Fatal("real-client tested adapters must be enabled")
	}
	if _, ok := AdapterFor("claude-code"); !ok {
		t.Fatal("Claude Code adapter implementation is missing")
	}
	if _, ok := AdapterFor("codex-cli"); !ok {
		t.Fatal("Codex CLI adapter implementation is missing")
	}
	if _, ok := AdapterFor("opencode"); !ok {
		t.Fatal("OpenCode adapter implementation is missing")
	}
	if _, ok := AdapterFor("gemini-cli"); !ok {
		t.Fatal("Gemini CLI adapter implementation is missing")
	}
}

func TestRegistryReturnsDefensiveCopy(t *testing.T) {
	items := Registry()
	items[0].Name = "tampered"
	d, _ := Lookup("claude-code")
	if d.Name == "tampered" {
		t.Fatal("registry mutation escaped its defensive copy")
	}
}
