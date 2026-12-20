package server

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type runCommandInput struct {
	Agent       string `json:"agent" jsonschema:"agent_id or hostname"`
	Command     string `json:"command" jsonschema:"command line to execute on the agent"`
	Shell       string `json:"shell,omitempty" jsonschema:"powershell (default), cmd, shell or custom"`
	CustomShell string `json:"custom_shell,omitempty" jsonschema:"shell binary used when shell is custom"`
	Timeout     int    `json:"timeout,omitempty" jsonschema:"seconds the command may run on the agent (default 60, max 900)"`
	RunAsUser   bool   `json:"run_as_user,omitempty" jsonschema:"run as the logged-in interactive user instead of SYSTEM"`
}

type runScriptInput struct {
	Agent     string   `json:"agent" jsonschema:"agent_id or hostname"`
	Script    string   `json:"script" jsonschema:"numeric script id or (part of) the script name"`
	Args      []string `json:"args,omitempty" jsonschema:"positional script arguments"`
	EnvVars   []string `json:"env_vars,omitempty" jsonschema:"extra environment variables as NAME=value"`
	Timeout   int      `json:"timeout,omitempty" jsonschema:"seconds to let the script run (default: the script's default_timeout)"`
	RunAsUser bool     `json:"run_as_user,omitempty" jsonschema:"run as the logged-in interactive user instead of SYSTEM"`
	Wait      *bool    `json:"wait,omitempty" jsonschema:"wait for output (default true). false queues the script and returns immediately"`
}

type runChecksInput struct {
	Agent string `json:"agent" jsonschema:"agent_id or hostname"`
}

type runTaskInput struct {
	TaskID int    `json:"task_id" jsonschema:"numeric automated task id from trmm_list_tasks"`
	Agent  string `json:"agent,omitempty" jsonschema:"for policy tasks: the agent_id or hostname to run it on"`
}

type rebootAgentInput struct {
	Agent string `json:"agent" jsonschema:"agent_id or hostname"`
}

type updatesActionInput struct {
	Agent string `json:"agent" jsonschema:"agent_id or hostname"`
}

type serviceActionInput struct {
	Agent   string `json:"agent" jsonschema:"agent_id or hostname"`
	Service string `json:"service" jsonschema:"Windows service name, for example Spooler"`
	Action  string `json:"action" jsonschema:"start, stop or restart"`
}

type addNoteInput struct {
	Agent string `json:"agent" jsonschema:"agent_id or hostname"`
	Note  string `json:"note" jsonschema:"note text to attach to the agent"`
}

type cancelPendingActionInput struct {
	ActionID int `json:"action_id" jsonschema:"pending action id from trmm_pending_actions"`
}

func (s *Server) registerActionTools(srv *mcp.Server) {
	addWriteTool(srv, "trmm_run_command",
		"Run a shell command on an agent and return stdout, stderr and the exit code. Blocks until the agent answers or the timeout expires.",
		false, true, s.toolRunCommand)
	addWriteTool(srv, "trmm_run_script",
		"Run a script from the Tactical script library on an agent. By default waits for output; set wait=false to queue it.",
		false, true, s.toolRunScript)
	addWriteTool(srv, "trmm_run_checks",
		"Ask an agent to run all of its assigned checks now.",
		true, false, s.toolRunChecks)
	addWriteTool(srv, "trmm_run_task",
		"Run an automated task (scheduled script or command) now, optionally targeting one agent for a policy task.",
		false, true, s.toolRunTask)
	addWriteTool(srv, "trmm_reboot_agent",
		"Reboot an agent immediately. The agent does not warn logged-in users.",
		true, true, s.toolRebootAgent)
	addWriteTool(srv, "trmm_install_updates",
		"Install the approved Windows updates on an agent and reboot if the patch policy allows it.",
		false, true, s.toolInstallUpdates)
	addWriteTool(srv, "trmm_scan_updates",
		"Start a Windows update scan on an agent. Results appear under trmm_agent_updates when the scan finishes.",
		true, false, s.toolScanUpdates)
	addWriteTool(srv, "trmm_service_action",
		"Start, stop or restart a Windows service on an agent.",
		false, true, s.toolServiceAction)
	addWriteTool(srv, "trmm_add_agent_note",
		"Attach a note to an agent's record in Tactical RMM.",
		false, false, s.toolAddNote)
	addWriteTool(srv, "trmm_cancel_pending_action",
		"Cancel a pending action, for example a scheduled reboot, by its id.",
		false, false, s.toolCancelPendingAction)
}

func (s *Server) toolRunCommand(ctx context.Context, req *mcp.CallToolRequest, in runCommandInput) (*mcp.CallToolResult, any, error) {
	ref, err := s.resolveAgentForWrite(ctx, in.Agent)
	if err != nil {
		return nil, nil, err
	}
	if strings.TrimSpace(in.Command) == "" {
		return nil, nil, fmt.Errorf("command is required")
	}
	shell := strings.ToLower(strings.TrimSpace(in.Shell))
	if shell == "" {
		shell = "powershell"
	}
	switch shell {
	case "powershell", "cmd", "shell", "custom":
	default:
		return nil, nil, fmt.Errorf("shell must be powershell, cmd, shell or custom")
	}
	if shell == "custom" && strings.TrimSpace(in.CustomShell) == "" {
		return nil, nil, fmt.Errorf("custom_shell is required when shell is custom")
	}
	timeout := in.Timeout
	if timeout <= 0 {
		timeout = 60
	}
	if timeout > 900 {
		timeout = 900
	}

	body := map[string]any{
		"cmd":          in.Command,
		"shell":        shell,
		"custom_shell": in.CustomShell,
		"timeout":      timeout,
		"run_as_user":  in.RunAsUser,
	}
	approval, err := s.confirmation.require(req, fmt.Sprintf(
		"Run command on %s\nShell: %s\nTimeout: %d seconds\nRun as logged-in user: %t\nCommand:\n%s",
		ref.label(), shell, timeout, in.RunAsUser, in.Command,
	))
	if err != nil {
		return nil, nil, err
	}
	if approval != nil {
		return approval, nil, nil
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(timeout+60)*time.Second)
	defer cancel()

	raw, err := s.api.Post(ctx, fmt.Sprintf("/agents/%s/cmd/", url.PathEscape(ref.ID)), body)
	if err != nil {
		return nil, nil, err
	}
	s.log.Info("command sent", "agent", ref.ID, "shell", shell, "timeout", timeout)
	return s.respond(fmt.Sprintf("Command on %s (shell %s, timeout %ds)\n\n%s", ref.label(), shell, timeout, s.commandOutput(raw)))
}

func (s *Server) toolRunScript(ctx context.Context, req *mcp.CallToolRequest, in runScriptInput) (*mcp.CallToolResult, any, error) {
	ref, err := s.resolveAgentForWrite(ctx, in.Agent)
	if err != nil {
		return nil, nil, err
	}
	script, err := s.resolveScript(ctx, in.Script)
	if err != nil {
		return nil, nil, err
	}

	timeout := in.Timeout
	if timeout <= 0 {
		timeout = script.DefaultTimeout
	}
	if timeout <= 0 {
		timeout = 120
	}
	if timeout > 1800 {
		timeout = 1800
	}

	wait := true
	if in.Wait != nil {
		wait = *in.Wait
	}
	output := "wait"
	deadline := time.Duration(timeout+60) * time.Second
	if !wait {
		output = ""
		deadline = 90 * time.Second
	}

	args := in.Args
	if args == nil {
		args = []string{}
	}
	envVars := in.EnvVars
	if envVars == nil {
		envVars = []string{}
	}

	body := map[string]any{
		"script":      script.ID,
		"output":      output,
		"args":        args,
		"run_as_user": in.RunAsUser,
		"env_vars":    envVars,
		"timeout":     timeout,
	}
	envNames := make([]string, 0, len(envVars))
	for _, entry := range envVars {
		name, _, _ := strings.Cut(entry, "=")
		envNames = append(envNames, name)
	}
	approval, err := s.confirmation.require(req, fmt.Sprintf(
		"Run script %q (id %d) on %s\nTimeout: %d seconds\nWait for output: %t\nRun as logged-in user: %t\nArguments: %q\nEnvironment variable names (values omitted): %s",
		script.Name, script.ID, ref.label(), timeout, wait, in.RunAsUser, args, strings.Join(envNames, ", "),
	))
	if err != nil {
		return nil, nil, err
	}
	if approval != nil {
		return approval, nil, nil
	}
	ctx, cancel := context.WithTimeout(ctx, deadline)
	defer cancel()

	raw, err := s.api.Post(ctx, fmt.Sprintf("/agents/%s/runscript/", url.PathEscape(ref.ID)), body)
	if err != nil {
		return nil, nil, err
	}
	s.log.Info("script queued", "agent", ref.ID, "script", script.ID, "wait", wait)

	header := fmt.Sprintf("Script \"%s\" (id %d) on %s, timeout %ds, wait=%t",
		script.Name, script.ID, ref.label(), timeout, wait)
	if !wait {
		return s.respond(header + "\n\n" + s.responseText(raw))
	}
	return s.respond(header + "\n\n" + s.commandOutput(raw))
}

func (s *Server) toolRunChecks(ctx context.Context, req *mcp.CallToolRequest, in runChecksInput) (*mcp.CallToolResult, any, error) {
	ref, err := s.resolveAgentForWrite(ctx, in.Agent)
	if err != nil {
		return nil, nil, err
	}
	approval, err := s.confirmation.require(req, fmt.Sprintf("Run all assigned checks now on %s.", ref.label()))
	if err != nil {
		return nil, nil, err
	}
	if approval != nil {
		return approval, nil, nil
	}
	raw, err := s.api.Post(ctx, fmt.Sprintf("/checks/%s/run/", url.PathEscape(ref.ID)), map[string]any{})
	if err != nil {
		return nil, nil, err
	}
	return s.respond(s.responseText(raw))
}

func (s *Server) toolRunTask(ctx context.Context, req *mcp.CallToolRequest, in runTaskInput) (*mcp.CallToolResult, any, error) {
	if in.TaskID <= 0 {
		return nil, nil, fmt.Errorf("task_id is required")
	}
	body := map[string]any{}
	target := "the task's configured targets"
	if strings.TrimSpace(in.Agent) != "" {
		ref, err := s.resolveAgentForWrite(ctx, in.Agent)
		if err != nil {
			return nil, nil, err
		}
		body["agent_id"] = ref.ID
		target = ref.label()
	}
	approval, err := s.confirmation.require(req, fmt.Sprintf("Run automated task id %d now on %s.", in.TaskID, target))
	if err != nil {
		return nil, nil, err
	}
	if approval != nil {
		return approval, nil, nil
	}
	raw, err := s.api.Post(ctx, fmt.Sprintf("/tasks/%d/run/", in.TaskID), body)
	if err != nil {
		return nil, nil, err
	}
	s.log.Info("task started", "task", in.TaskID, "agent", in.Agent)
	return s.respond(s.responseText(raw))
}

func (s *Server) toolRebootAgent(ctx context.Context, req *mcp.CallToolRequest, in rebootAgentInput) (*mcp.CallToolResult, any, error) {
	ref, err := s.resolveAgentForWrite(ctx, in.Agent)
	if err != nil {
		return nil, nil, err
	}
	approval, err := s.confirmation.require(req, fmt.Sprintf("Immediately reboot %s. Logged-in users will not be warned.", ref.label()))
	if err != nil {
		return nil, nil, err
	}
	if approval != nil {
		return approval, nil, nil
	}
	raw, err := s.api.Post(ctx, fmt.Sprintf("/agents/%s/reboot/", url.PathEscape(ref.ID)), map[string]any{})
	if err != nil {
		return nil, nil, err
	}
	s.log.Info("reboot requested", "agent", ref.ID)
	return s.respond(fmt.Sprintf("Reboot requested for %s: %s", ref.label(), s.responseText(raw)))
}

func (s *Server) toolInstallUpdates(ctx context.Context, req *mcp.CallToolRequest, in updatesActionInput) (*mcp.CallToolResult, any, error) {
	ref, err := s.resolveAgentForWrite(ctx, in.Agent)
	if err != nil {
		return nil, nil, err
	}
	approval, err := s.confirmation.require(req, fmt.Sprintf("Install approved Windows updates on %s. Tactical policy may reboot the agent.", ref.label()))
	if err != nil {
		return nil, nil, err
	}
	if approval != nil {
		return approval, nil, nil
	}
	raw, err := s.api.Post(ctx, fmt.Sprintf("/winupdate/%s/install/", url.PathEscape(ref.ID)), map[string]any{})
	if err != nil {
		return nil, nil, err
	}
	s.log.Info("patch install requested", "agent", ref.ID)
	return s.respond(fmt.Sprintf("Patch install on %s: %s", ref.label(), s.responseText(raw)))
}

func (s *Server) toolScanUpdates(ctx context.Context, req *mcp.CallToolRequest, in updatesActionInput) (*mcp.CallToolResult, any, error) {
	ref, err := s.resolveAgentForWrite(ctx, in.Agent)
	if err != nil {
		return nil, nil, err
	}
	approval, err := s.confirmation.require(req, fmt.Sprintf("Start a Windows update scan on %s.", ref.label()))
	if err != nil {
		return nil, nil, err
	}
	if approval != nil {
		return approval, nil, nil
	}
	raw, err := s.api.Post(ctx, fmt.Sprintf("/winupdate/%s/scan/", url.PathEscape(ref.ID)), map[string]any{})
	if err != nil {
		return nil, nil, err
	}
	return s.respond(fmt.Sprintf("Update scan on %s: %s", ref.label(), s.responseText(raw)))
}

func (s *Server) toolServiceAction(ctx context.Context, req *mcp.CallToolRequest, in serviceActionInput) (*mcp.CallToolResult, any, error) {
	ref, err := s.resolveAgentForWrite(ctx, in.Agent)
	if err != nil {
		return nil, nil, err
	}
	service := strings.TrimSpace(in.Service)
	if service == "" {
		return nil, nil, fmt.Errorf("service is required")
	}
	action := strings.ToLower(strings.TrimSpace(in.Action))
	switch action {
	case "start", "stop", "restart":
	default:
		return nil, nil, fmt.Errorf("action must be start, stop or restart")
	}
	approval, err := s.confirmation.require(req, fmt.Sprintf("%s Windows service %q on %s.", action, service, ref.label()))
	if err != nil {
		return nil, nil, err
	}
	if approval != nil {
		return approval, nil, nil
	}

	// The server can wait up to 64s for a restart (stop then start).
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	raw, err := s.api.Post(ctx, fmt.Sprintf("/services/%s/%s/", url.PathEscape(ref.ID), url.PathEscape(service)),
		map[string]any{"sv_action": action})
	if err != nil {
		return nil, nil, err
	}
	s.log.Info("service action", "agent", ref.ID, "service", service, "action", action)
	return s.respond(fmt.Sprintf("%s %s on %s: %s", action, service, ref.label(), s.responseText(raw)))
}

func (s *Server) toolAddNote(ctx context.Context, req *mcp.CallToolRequest, in addNoteInput) (*mcp.CallToolResult, any, error) {
	ref, err := s.resolveAgentForWrite(ctx, in.Agent)
	if err != nil {
		return nil, nil, err
	}
	if strings.TrimSpace(in.Note) == "" {
		return nil, nil, fmt.Errorf("note is required")
	}
	approval, err := s.confirmation.require(req, fmt.Sprintf("Add this note to %s:\n%s", ref.label(), in.Note))
	if err != nil {
		return nil, nil, err
	}
	if approval != nil {
		return approval, nil, nil
	}
	raw, err := s.api.Post(ctx, fmt.Sprintf("/agents/%s/notes/", url.PathEscape(ref.ID)), map[string]any{
		"agent_id": ref.ID,
		"note":     in.Note,
	})
	if err != nil {
		return nil, nil, err
	}
	return s.respond(fmt.Sprintf("Note added to %s: %s", ref.label(), s.responseText(raw)))
}

func (s *Server) toolCancelPendingAction(ctx context.Context, req *mcp.CallToolRequest, in cancelPendingActionInput) (*mcp.CallToolResult, any, error) {
	if in.ActionID <= 0 {
		return nil, nil, fmt.Errorf("action_id is required")
	}
	approval, err := s.confirmation.require(req, fmt.Sprintf("Cancel Tactical RMM pending action id %d.", in.ActionID))
	if err != nil {
		return nil, nil, err
	}
	if approval != nil {
		return approval, nil, nil
	}
	raw, err := s.api.Delete(ctx, fmt.Sprintf("/logs/pendingactions/%d/", in.ActionID))
	if err != nil {
		return nil, nil, err
	}
	return s.respond(s.responseText(raw))
}
