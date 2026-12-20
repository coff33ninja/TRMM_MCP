package server

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/coff33ninja/trmm-mcp/internal/trmm"
)

type agentRef struct {
	ID       string
	Hostname string
	Client   string
	Site     string
}

func (r agentRef) label() string {
	switch {
	case r.Hostname != "" && r.Hostname != r.ID:
		return fmt.Sprintf("%s (%s)", r.Hostname, joinNonEmpty("/", r.Client, r.Site))
	case r.Hostname != "":
		return r.Hostname
	default:
		return r.ID
	}
}

// looksLikeAgentID reports whether ref is a plausible Tactical agent_id.
func looksLikeAgentID(ref string) bool {
	if len(ref) < 32 {
		return false
	}
	for _, c := range ref {
		switch {
		case c >= 'a' && c <= 'z':
		case c >= 'A' && c <= 'Z':
		case c >= '0' && c <= '9':
		default:
			return false
		}
	}
	return true
}

// resolveAgent accepts an agent_id or a hostname (exact, then substring) and
// returns a reference that every agent tool can use.
func (s *Server) resolveAgent(ctx context.Context, ref string) (agentRef, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return agentRef{}, fmt.Errorf("agent is required: pass the agent_id or hostname")
	}
	if looksLikeAgentID(ref) {
		return agentRef{ID: ref, Hostname: ref}, nil
	}

	agents, err := s.decodeAgentList(ctx)
	if err != nil {
		return agentRef{}, err
	}

	var exact, partial []agentRef
	needle := strings.ToLower(ref)
	for _, a := range agents {
		r := agentRef{ID: a.AgentID, Hostname: a.Hostname, Client: a.ClientName, Site: a.SiteName}
		switch {
		case strings.EqualFold(a.Hostname, ref):
			exact = append(exact, r)
		case strings.Contains(strings.ToLower(a.Hostname), needle):
			partial = append(partial, r)
		}
	}

	switch {
	case len(exact) == 1:
		return exact[0], nil
	case len(exact) > 1:
		return agentRef{}, ambiguousAgent(ref, exact)
	case len(partial) == 1:
		return partial[0], nil
	case len(partial) > 1:
		return agentRef{}, ambiguousAgent(ref, partial)
	}

	hints := make([]string, 0, 10)
	for i, a := range agents {
		if i == 10 {
			break
		}
		hints = append(hints, a.Hostname)
	}
	if len(hints) == 0 {
		return agentRef{}, fmt.Errorf("no agent matches %q and this instance has no agents", ref)
	}
	return agentRef{}, fmt.Errorf("no agent matches %q. Known hostnames: %s", ref, strings.Join(hints, ", "))
}

func (s *Server) resolveAgentForWrite(ctx context.Context, ref string) (agentRef, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return agentRef{}, fmt.Errorf("agent is required: pass the exact agent_id or hostname")
	}

	agents, err := s.decodeAgentList(ctx)
	if err != nil {
		return agentRef{}, err
	}

	var matches []agentRef
	for _, a := range agents {
		if a.AgentID == ref || strings.EqualFold(a.Hostname, ref) {
			matches = append(matches, agentRef{
				ID:       a.AgentID,
				Hostname: a.Hostname,
				Client:   a.ClientName,
				Site:     a.SiteName,
			})
		}
	}
	switch len(matches) {
	case 1:
		return matches[0], nil
	case 0:
		return agentRef{}, fmt.Errorf("no exact agent_id or hostname matches %q; pass the full agent_id or exact hostname", ref)
	default:
		return agentRef{}, ambiguousAgent(ref, matches)
	}
}

func ambiguousAgent(ref string, refs []agentRef) error {
	var b strings.Builder
	fmt.Fprintf(&b, "%q matches %d agents; pass the agent_id instead:", ref, len(refs))
	for i, r := range refs {
		if i == 10 {
			b.WriteString("\n  …")
			break
		}
		fmt.Fprintf(&b, "\n  - %s  client=%s site=%s id=%s", r.Hostname, dash(r.Client), dash(r.Site), r.ID)
	}
	return fmt.Errorf("%s", b.String())
}

// resolveScript accepts a numeric id or a script name (exact, then substring).
func (s *Server) resolveScript(ctx context.Context, ref string) (trmm.Script, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return trmm.Script{}, fmt.Errorf("script is required: pass the numeric script id or its name")
	}
	if id, err := strconv.Atoi(ref); err == nil && id > 0 {
		raw, err := s.api.Get(ctx, fmt.Sprintf("/scripts/%d/", id), nil)
		if err != nil {
			return trmm.Script{}, err
		}
		var script trmm.Script
		if err := json.Unmarshal(raw, &script); err != nil {
			return trmm.Script{}, fmt.Errorf("decode script %d: %w", id, err)
		}
		return script, nil
	}

	scripts, err := s.listScripts(ctx)
	if err != nil {
		return trmm.Script{}, err
	}

	var exact, partial []trmm.Script
	needle := strings.ToLower(ref)
	for _, sc := range scripts {
		switch {
		case strings.EqualFold(sc.Name, ref):
			exact = append(exact, sc)
		case strings.Contains(strings.ToLower(sc.Name), needle):
			partial = append(partial, sc)
		}
	}

	switch {
	case len(exact) == 1:
		return exact[0], nil
	case len(exact) > 1:
		return trmm.Script{}, ambiguousScript(ref, exact)
	case len(partial) == 1:
		return partial[0], nil
	case len(partial) > 1:
		return trmm.Script{}, ambiguousScript(ref, partial)
	default:
		return trmm.Script{}, fmt.Errorf("no script name contains %q; use trmm_list_scripts to search by category or shell", ref)
	}
}

func ambiguousScript(ref string, scripts []trmm.Script) error {
	var b strings.Builder
	fmt.Fprintf(&b, "%q matches %d scripts; pass the numeric id instead:", ref, len(scripts))
	for i, sc := range scripts {
		if i == 12 {
			b.WriteString("\n  …")
			break
		}
		fmt.Fprintf(&b, "\n  - id=%d  %s  shell=%s", sc.ID, sc.Name, sc.Shell)
	}
	return fmt.Errorf("%s", b.String())
}

// resolveClientID maps a client name or id to a Tactical client id.
func (s *Server) resolveClientID(ctx context.Context, ref string) (int, string, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return 0, "", fmt.Errorf("client is required")
	}
	clients, err := s.listClients(ctx)
	if err != nil {
		return 0, "", err
	}
	if id, err := strconv.Atoi(ref); err == nil {
		for _, c := range clients {
			if c.ID == id {
				return c.ID, c.Name, nil
			}
		}
		return 0, "", fmt.Errorf("client id %d not found", id)
	}

	var exact, partial []trmm.RMMClient
	needle := strings.ToLower(ref)
	for _, c := range clients {
		switch {
		case strings.EqualFold(c.Name, ref):
			exact = append(exact, c)
		case strings.Contains(strings.ToLower(c.Name), needle):
			partial = append(partial, c)
		}
	}
	switch {
	case len(exact) == 1:
		return exact[0].ID, exact[0].Name, nil
	case len(partial) == 1:
		return partial[0].ID, partial[0].Name, nil
	case len(exact)+len(partial) > 1:
		names := make([]string, 0, len(exact)+len(partial))
		for _, c := range append(exact, partial...) {
			names = append(names, fmt.Sprintf("%d=%s", c.ID, c.Name))
		}
		return 0, "", fmt.Errorf("client %q is ambiguous; use the id: %s", ref, strings.Join(names, ", "))
	default:
		return 0, "", fmt.Errorf("no client matches %q", ref)
	}
}

func (s *Server) listClients(ctx context.Context) ([]trmm.RMMClient, error) {
	raw, err := s.api.Get(ctx, "/clients/", nil)
	if err != nil {
		return nil, err
	}
	var clients []trmm.RMMClient
	if err := json.Unmarshal(raw, &clients); err != nil {
		return nil, fmt.Errorf("decode client list: %w", err)
	}
	return clients, nil
}

func (s *Server) listScripts(ctx context.Context) ([]trmm.Script, error) {
	raw, err := s.api.Get(ctx, "/scripts/", nil)
	if err != nil {
		return nil, err
	}
	var scripts []trmm.Script
	if err := json.Unmarshal(raw, &scripts); err != nil {
		return nil, fmt.Errorf("decode script list: %w", err)
	}
	return scripts, nil
}
