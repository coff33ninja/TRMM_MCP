package cliadapter

// Definition describes the client-specific isolation boundary used by the
// shared staged CLI transaction engine. ApplyEnabled is true only after a
// client/version passes disposable-profile integration tests.
type Definition struct {
	ID               string `json:"id"`
	Name             string `json:"name"`
	Strategy         string `json:"strategy"`
	StageEnvironment string `json:"stage_environment,omitempty"`
	StageConfigName  string `json:"stage_config_name,omitempty"`
	MinimumVersion   string `json:"minimum_version,omitempty"`
	MaximumVersion   string `json:"maximum_version,omitempty"`
	ApplyEnabled     bool   `json:"apply_enabled"`
	SupportStatus    string `json:"support_status"`
}

var definitions = []Definition{
	{ID: "claude-code", Name: "Claude Code", Strategy: "native-cli-staged", StageEnvironment: "CLAUDE_CONFIG_DIR", StageConfigName: ".claude.json", MinimumVersion: "2.1.332", MaximumVersion: "2.1.332", ApplyEnabled: true, SupportStatus: "supported"},
	{ID: "codex-cli", Name: "Codex CLI", Strategy: "native-cli-staged", StageEnvironment: "CODEX_HOME", StageConfigName: "config.toml", MinimumVersion: "0.146.1", MaximumVersion: "0.146.1", ApplyEnabled: true, SupportStatus: "supported"},
	{ID: "opencode", Name: "OpenCode", Strategy: "native-cli-staged", StageEnvironment: "OPENCODE_CONFIG_DIR", StageConfigName: "opencode.json", MinimumVersion: "2.6.4", MaximumVersion: "2.6.4", ApplyEnabled: true, SupportStatus: "supported"},
	{ID: "gemini-cli", Name: "Gemini CLI", Strategy: "native-cli-staged", StageEnvironment: "GEMINI_CLI_HOME", StageConfigName: ".gemini/settings.json", MinimumVersion: "0.74.1", MaximumVersion: "0.74.1", ApplyEnabled: true, SupportStatus: "supported"},
}

// ClientAdapter is the extension point for client-specific CLI behavior. The
// transaction engine owns locking, isolated staging, validation sequencing,
// latest-document merge orchestration, backup and guarded undo.
type ClientAdapter interface {
	Definition() Definition
	BuildAddArgs(name, binary string, serverArgs []string, env map[string]string) ([]string, error)
	Inspect(configPath, name, binary string, serverArgs []string, env map[string]string) (string, string, error)
	VerifyStaged(before []byte, beforeExists bool, after []byte, afterExists bool, name string) error
	Merge(latest []byte, latestExists bool, staged []byte, name, binary string, serverArgs []string, env map[string]string) ([]byte, bool, error)
}

type nativeCLIAdapter struct{ id string }

func (a nativeCLIAdapter) Definition() Definition { d, _ := Lookup(a.id); return d }
func (a nativeCLIAdapter) BuildAddArgs(name, binary string, serverArgs []string, env map[string]string) ([]string, error) {
	return buildAddArgsForClient(a.id, name, binary, serverArgs, env)
}
func (a nativeCLIAdapter) Inspect(path, name, binary string, serverArgs []string, env map[string]string) (string, string, error) {
	return inspectWithEnvForClient(a.id, path, name, binary, serverArgs, env)
}
func (a nativeCLIAdapter) VerifyStaged(before []byte, beforeExists bool, after []byte, afterExists bool, name string) error {
	return verifyOnlyRegistrationChangedForClient(a.id, before, beforeExists, after, afterExists, name)
}
func (a nativeCLIAdapter) Merge(latest []byte, latestExists bool, staged []byte, name, binary string, serverArgs []string, env map[string]string) ([]byte, bool, error) {
	return mergeStagedRegistrationForClient(a.id, latest, latestExists, staged, name, binary, serverArgs, env)
}

// AdapterFor returns only adapters whose apply path has passed the required
// disposable-profile compatibility tests. Preview definitions are discoverable
// through Registry but cannot be used to mutate a client profile.
func AdapterFor(id string) (ClientAdapter, bool) {
	d, ok := Lookup(id)
	if !ok || !d.ApplyEnabled {
		return nil, false
	}
	return nativeCLIAdapter{id: id}, true
}

func Registry() []Definition {
	out := make([]Definition, len(definitions))
	copy(out, definitions)
	return out
}
func Lookup(id string) (Definition, bool) {
	for _, d := range definitions {
		if d.ID == id {
			return d, true
		}
	}
	return Definition{}, false
}
