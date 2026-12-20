package clients

import "testing"

func TestSupportedCLICompatibilityRanges(t *testing.T) {
	for _, test := range []struct {
		id, version string
		want        bool
	}{
		{"claude-code", "2.1.332", true},
		{"claude-code", "2.1.331", false},
		{"claude-code", "2.2.0", false},
		{"codex-cli", "0.146.1", true},
		{"codex-cli", "0.146.2", false},
		{"codex-cli", "0.145.9", false},
		{"opencode", "2.6.4", true},
		{"opencode", "2.6.5", false},
		{"gemini-cli", "0.74.1", true},
		{"gemini-cli", "0.75.0", false},
	} {
		if got := IsSupportedVersion(test.id, test.version); got != test.want {
			t.Errorf("IsSupportedVersion(%q, %q) = %v, want %v", test.id, test.version, got, test.want)
		}
	}
}

func TestParseVersionOutput(t *testing.T) {
	cases := []struct{ id, output, want string }{
		{"claude-code", "2.1.332 (Claude Code)", "2.1.332"},
		{"codex-cli", "codex-cli 0.146.1", "0.146.1"},
		{"opencode", "opencode v2.6.4", "2.6.4"},
		{"gemini-cli", "0.74.1", "0.74.1"},
	}
	for _, tc := range cases {
		got, err := ParseVersionOutput(tc.id, []byte(tc.output))
		if err != nil || got != tc.want {
			t.Errorf("ParseVersionOutput(%q) = %q, %v; want %q", tc.id, got, err, tc.want)
		}
	}
}
