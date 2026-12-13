package server

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/coff33ninja/trmm-mcp/internal/releases"
	"github.com/coff33ninja/trmm-mcp/internal/version"
)

type projectInfoInput struct{}
type releaseLatestInput struct {
	Channel string `json:"channel,omitempty" jsonschema:"release channel: stable or prerelease (default stable)"`
}
type releaseHistoryInput struct {
	Limit   int    `json:"limit,omitempty" jsonschema:"maximum number of releases to return (default 10, maximum 20)"`
	Channel string `json:"channel,omitempty" jsonschema:"release channel: all, stable or prerelease (default all)"`
}
type releaseNotesInput struct {
	Version string `json:"version" jsonschema:"exact semantic version or Git tag, for example 0.1.0-rc.2"`
}
type updateCheckInput struct {
	Channel string `json:"channel,omitempty" jsonschema:"update channel: stable or prerelease (default stable)"`
}

type updaterHelper struct {
	Name      string `json:"name"`
	Available bool   `json:"available"`
	Path      string `json:"path,omitempty"`
}

func updaterHelperInfo() updaterHelper {
	name := "trmm-mcp-update"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	override := strings.TrimSpace(os.Getenv("TRMM_MCP_UPDATE_PATH"))
	executable, _ := os.Executable()
	candidate := override
	if candidate == "" && executable != "" {
		candidate = filepath.Join(filepath.Dir(executable), name)
	}
	path, ok := resolveUpdaterHelper(candidate, runtime.GOOS)
	return updaterHelper{Name: name, Available: ok, Path: path}
}

func updaterActivationInfo(helper updaterHelper) map[string]any {
	return updaterActivationInfoForOS(helper, runtime.GOOS)
}

func updaterActivationInfoForOS(helper updaterHelper, goos string) map[string]any {
	supported := goos == "windows"
	scope := "portable binary activation is not supported on this operating system; use the native installer or package manager"
	installation := scope
	var command []string
	if supported {
		scope = "Windows portable EXE only; MSI-managed and standard Program Files installations are rejected"
		installation = "Windows portable EXE activation is supported by the companion updater after explicit approval; MSI-managed and standard Program Files installations are excluded. Stop the server first. Use native installers for MSI, DEB, RPM, PKG and Flatpak packages."
		command = []string{"<updater_helper_path>", "activate", "--stage-dir", "<staging_dir>", "--install", "<portable_exe_path>", "--yes"}
		if helper.Available {
			command[0] = helper.Path
		}
	}
	return map[string]any{
		"update_installation":                               installation,
		"updater_installation_supported":                    supported,
		"updater_activation_platform":                       goos,
		"updater_activation_supported":                      supported,
		"updater_activation_scope":                          scope,
		"updater_activation_helper_available":               helper.Available,
		"updater_activation_command_template":               command,
		"updater_activation_requires_explicit_approval":     supported,
		"updater_activation_requires_server_stopped":        supported,
		"updater_activation_reverifies_signature":           supported,
		"updater_activation_retains_rollback":               supported,
		"updater_activation_msi_managed_installs_supported": false,
		"updater_activation_program_files_supported":        false,
		"updater_package_managed_update_guidance":           "Use the native installer or package manager for MSI, DEB, RPM, PKG and Flatpak. Portable activation rejects MSI-managed installations.",
		"mcp_update_check_read_only":                        true,
	}
}
func resolveUpdaterHelper(candidate, goos string) (string, bool) {
	if candidate == "" || !filepath.IsAbs(candidate) {
		return "", false
	}
	path, err := filepath.Abs(candidate)
	if err != nil {
		return "", false
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return "", false
	}
	if goos != "windows" && info.Mode().Perm()&0o111 == 0 {
		return "", false
	}
	return path, true
}

func (s *Server) registerReleaseTools(srv *mcp.Server) {
	addReadTool(srv, "project_info", "Describe this independent MCP project, its current build identity, source repository and release intelligence capabilities. Does not contact the Tactical RMM API.", s.toolProjectInfo)
	addReadTool(srv, "release_latest", "Read the latest published project release for the stable or prerelease channel from the official GitHub repository. Returns release notes and, when published, the validated machine-readable artifact manifest. Read-only; requires outbound GitHub API access.", s.toolReleaseLatest)
	addReadTool(srv, "release_history", "Read a bounded history of published project releases. Supports all, stable or prerelease channels. Read-only; requires outbound GitHub API access.", s.toolReleaseHistory)
	addReadTool(srv, "release_notes", "Read the exact release notes for a published semantic version or tag. Read-only; requires outbound GitHub API access.", s.toolReleaseNotes)
	addReadTool(srv, "update_check", "Compare this running build with the latest release on the selected channel. Reports helper availability, plan/stage commands and whether the companion updater supports explicitly approved Windows portable EXE activation. This MCP tool is read-only; package-managed installations must use their native installer.", s.toolUpdateCheck)
}
func (s *Server) toolProjectInfo(_ context.Context, _ *mcp.CallToolRequest, _ projectInfoInput) (*mcp.CallToolResult, any, error) {
	helper := updaterHelperInfo()
	info := map[string]any{"project": "Agent Systems Bridge", "component": "core-mcp", "repository": "https://github.com/" + releases.DefaultRepository, "module": "github.com/coff33ninja/trmm-mcp", "independent": true, "tactical_rmm_affiliation": false, "first_integration": "Tactical RMM API adapter", "version": version.Version, "commit": version.Commit, "build_time_utc": version.Date, "dirty": version.Dirty, "release_manifest_schema": 1, "release_channels": []string{"stable", "prerelease"}, "updater_helper": helper}
	for key, value := range updaterActivationInfo(helper) {
		info[key] = value
	}
	return s.jsonResponse(info)
}
func selectLatestRelease(rs []releases.Release, channel string) *releases.Release {
	var latest *releases.Release
	for i := range rs {
		if rs[i].Draft || rs[i].Prerelease != (channel == "prerelease") {
			continue
		}
		if _, err := releases.CompareVersions(rs[i].TagName, rs[i].TagName); err != nil {
			continue
		}
		if latest == nil {
			latest = &rs[i]
			continue
		}
		comparison, err := releases.CompareVersions(rs[i].TagName, latest.TagName)
		if err == nil && comparison > 0 {
			latest = &rs[i]
		}
	}
	return latest
}

func (s *Server) toolReleaseLatest(ctx context.Context, _ *mcp.CallToolRequest, in releaseLatestInput) (*mcp.CallToolResult, any, error) {
	if err := s.requireReleaseClient(); err != nil {
		return nil, nil, err
	}
	channel := strings.ToLower(strings.TrimSpace(in.Channel))
	if channel == "" {
		channel = "stable"
	}
	if channel != "stable" && channel != "prerelease" {
		return nil, nil, fmt.Errorf("channel must be stable or prerelease")
	}
	rs, err := s.releaseClient.List(ctx, 100)
	if err != nil {
		return nil, nil, err
	}
	latest := selectLatestRelease(rs, channel)
	if latest == nil {
		return nil, nil, fmt.Errorf("no published %s release was found", channel)
	}
	return s.releaseDetail(ctx, *latest)
}
func (s *Server) toolReleaseHistory(ctx context.Context, _ *mcp.CallToolRequest, in releaseHistoryInput) (*mcp.CallToolResult, any, error) {
	if err := s.requireReleaseClient(); err != nil {
		return nil, nil, err
	}
	limit := in.Limit
	if limit == 0 {
		limit = 10
	}
	if limit < 1 || limit > 20 {
		return nil, nil, fmt.Errorf("limit must be between 1 and 20")
	}
	channel := strings.ToLower(strings.TrimSpace(in.Channel))
	if channel == "" {
		channel = "all"
	}
	if channel != "all" && channel != "stable" && channel != "prerelease" {
		return nil, nil, fmt.Errorf("channel must be all, stable or prerelease")
	}
	rs, err := s.releaseClient.List(ctx, 100)
	if err != nil {
		return nil, nil, err
	}
	out := make([]map[string]any, 0, limit)
	for _, r := range rs {
		if channel == "all" || (channel == "stable" && !r.Prerelease) || (channel == "prerelease" && r.Prerelease) {
			assetNames := make([]string, 0, len(r.Assets))
			for _, asset := range r.Assets {
				assetNames = append(assetNames, asset.Name)
			}
			out = append(out, map[string]any{"tag": r.TagName, "name": r.Name, "published_at": r.PublishedAt, "prerelease": r.Prerelease, "url": r.HTMLURL, "assets": assetNames})
			if len(out) == limit {
				break
			}
		}
	}
	return s.jsonResponse(map[string]any{"repository": releases.DefaultRepository, "channel": channel, "count": len(out), "releases": out})
}
func (s *Server) toolReleaseNotes(ctx context.Context, _ *mcp.CallToolRequest, in releaseNotesInput) (*mcp.CallToolResult, any, error) {
	if err := s.requireReleaseClient(); err != nil {
		return nil, nil, err
	}
	tag := strings.TrimSpace(in.Version)
	if tag == "" {
		return nil, nil, fmt.Errorf("version is required")
	}
	tag = strings.TrimPrefix(tag, "v")
	r, err := s.releaseClient.Get(ctx, "v"+tag)
	if err != nil {
		return nil, nil, err
	}
	return s.jsonResponse(map[string]any{"version": r.TagName, "name": r.Name, "published_at": r.PublishedAt, "url": r.HTMLURL, "notes": r.Body})
}
func (s *Server) toolUpdateCheck(ctx context.Context, _ *mcp.CallToolRequest, in updateCheckInput) (*mcp.CallToolResult, any, error) {
	if err := s.requireReleaseClient(); err != nil {
		return nil, nil, err
	}
	channel := strings.ToLower(strings.TrimSpace(in.Channel))
	if channel == "" {
		channel = "stable"
	}
	if channel != "stable" && channel != "prerelease" {
		return nil, nil, fmt.Errorf("channel must be stable or prerelease")
	}
	rs, err := s.releaseClient.List(ctx, 100)
	if err != nil {
		return nil, nil, err
	}
	latest := selectLatestRelease(rs, channel)
	if latest == nil {
		return nil, nil, fmt.Errorf("no published %s release was found", channel)
	}
	helper := updaterHelperInfo()
	var planCommand, stageCommand []string
	if helper.Available {
		planCommand = []string{helper.Path, "plan", "--channel", channel}
		stageCommand = []string{helper.Path, "stage", "--channel", channel, "--yes"}
	}
	result := map[string]any{
		"installed_version":                        version.Version,
		"latest_version":                           strings.TrimPrefix(latest.TagName, "v"),
		"channel":                                  channel,
		"latest_release_url":                       latest.HTMLURL,
		"release_notes_tool":                       "release_notes",
		"update_available":                         false,
		"comparison":                               "unavailable",
		"companion_updater":                        helper,
		"updater_plan_command":                     planCommand,
		"updater_stage_command":                    stageCommand,
		"signature_verification":                   "The MCP check is metadata-only. The companion updater verifies the Sigstore manifest before staging and re-verifies it before Windows portable activation.",
		"updater_stage_requires_explicit_approval": true,
	}
	for key, value := range updaterActivationInfo(helper) {
		result[key] = value
	}
	cmp, compareErr := releases.CompareVersions(version.Version, latest.TagName)
	if compareErr != nil {
		result["comparison"] = "installed version is not a valid SemVer value"
	} else {
		result["comparison"] = "semantic version comparison"
		result["update_available"] = cmp < 0
		result["installed_is_newer"] = cmp > 0
		result["up_to_date"] = cmp == 0
	}
	return s.jsonResponse(result)
}
func (s *Server) requireReleaseClient() error {
	if s.releaseClient == nil {
		return fmt.Errorf("release intelligence is unavailable in this server instance")
	}
	return nil
}
func (s *Server) releaseDetail(ctx context.Context, r releases.Release) (*mcp.CallToolResult, any, error) {
	result := map[string]any{"release": r, "manifest": nil, "manifest_status": "not published"}
	if m, err := s.releaseClient.Manifest(ctx, r); err == nil {
		result["manifest"] = m
		result["manifest_status"] = "validated"
	} else {
		result["manifest_status"] = err.Error()
	}
	return s.jsonResponse(result)
}
func (s *Server) jsonResponse(v any) (*mcp.CallToolResult, any, error) {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return nil, nil, err
	}
	if s.cfg.Tactical.MaxOutputBytes > 0 && len(data) > s.cfg.Tactical.MaxOutputBytes {
		return nil, nil, fmt.Errorf("release information exceeds the configured %d-character response limit; request fewer releases or read one release at a time", s.cfg.Tactical.MaxOutputBytes)
	}
	return s.respond(string(data))
}
