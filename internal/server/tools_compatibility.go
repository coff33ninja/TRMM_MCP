package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/coff33ninja/trmm-mcp/docs/handbook"
	"github.com/coff33ninja/trmm-mcp/internal/trmm"
	"github.com/coff33ninja/trmm-mcp/internal/version"
)

type compatibilityProbeResult struct {
	Endpoint   string `json:"endpoint"`
	Method     string `json:"method"`
	Status     string `json:"status"`
	Category   string `json:"category,omitempty"`
	HTTPStatus int    `json:"http_status,omitempty"`
	Expected   string `json:"expected"`
	Observed   string `json:"observed,omitempty"`
}

type compatibilityReport struct {
	Status           string                     `json:"status"`
	TacticalVersion  string                     `json:"tactical_version,omitempty"`
	APIVersion       string                     `json:"api_version,omitempty"`
	TRMMVersion      string                     `json:"trmm_mcp_version"`
	TRMMCommit       string                     `json:"trmm_mcp_commit"`
	HandbookRevision string                     `json:"handbook_revision"`
	Probes           []compatibilityProbeResult `json:"probes"`
	Notes            []string                   `json:"notes"`
	NextStep         string                     `json:"next_step"`
}

func (s *Server) registerCompatibilityTools(srv *mcp.Server) {
	addReadTool(srv, "trmm_api_compatibility",
		"Run read-only Tactical RMM API compatibility probes. Checks core version metadata and the top-level response shapes of agents, clients, sites and scripts. Reports sanitized endpoint paths/statuses, Tactical version, this binary's build and handbook revision. Does not expose response bodies, credentials or tenant records. Potential drift is evidence to report to the trmm-mcp maintainer, not proof of an upstream change.",
		s.toolAPICompatibility)
}

func (s *Server) toolAPICompatibility(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
	report := compatibilityReport{
		Status:           "compatible",
		TRMMVersion:      version.Version,
		TRMMCommit:       version.Commit,
		HandbookRevision: handbook.Revision,
		Probes:           make([]compatibilityProbeResult, 0, 6),
		Notes: []string{
			"Only the listed safe read endpoints were checked. A successful report does not prove every Tactical API endpoint is compatible.",
			"Response bodies, API keys, tenant names, hostnames, agent IDs and private payload values are intentionally excluded.",
		},
		NextStep: "No compatibility issue was detected by these limited probes. Continue using purpose-built tools and report any reproducible endpoint or response-shape failure.",
	}

	versionRaw, err := s.api.Get(ctx, "/core/version/", nil)
	if err != nil {
		report.Probes = append(report.Probes, failedCompatibilityProbe("/core/version/", "non-empty version string", err))
	} else {
		apiVersion := decodeVersionValue(versionRaw)
		if apiVersion == "" {
			report.Probes = append(report.Probes, compatibilityProbeResult{
				Endpoint: "/core/version/", Method: "GET", Status: "failed",
				Category: "potential_drift", Expected: "non-empty version string",
				Observed: "empty, null or unrecognized version response",
			})
		} else {
			report.APIVersion = apiVersion
			report.Probes = append(report.Probes, compatibilityProbeResult{
				Endpoint: "/core/version/", Method: "GET", Status: "ok",
				Expected: "non-empty version string", Observed: "version value present",
			})
		}
	}

	dashRaw, err := s.api.Get(ctx, "/core/dashinfo/", nil)
	if err != nil {
		report.Probes = append(report.Probes, failedCompatibilityProbe("/core/dashinfo/", "JSON object containing a non-empty trmm_version string", err))
	} else {
		var dash map[string]json.RawMessage
		if err := json.Unmarshal(dashRaw, &dash); err != nil || dash == nil {
			report.Probes = append(report.Probes, compatibilityProbeResult{
				Endpoint: "/core/dashinfo/", Method: "GET", Status: "failed",
				Category: "potential_drift", Expected: "JSON object containing trmm_version",
				Observed: "response was not a JSON object",
			})
		} else {
			var tacticalVersion string
			if raw, ok := dash["trmm_version"]; !ok || json.Unmarshal(raw, &tacticalVersion) != nil || strings.TrimSpace(tacticalVersion) == "" {
				report.Probes = append(report.Probes, compatibilityProbeResult{
					Endpoint: "/core/dashinfo/", Method: "GET", Status: "failed",
					Category: "potential_drift", Expected: "non-empty trmm_version string",
					Observed: "required version field missing or changed type",
				})
			} else {
				report.TacticalVersion = tacticalVersion
				report.Probes = append(report.Probes, compatibilityProbeResult{
					Endpoint: "/core/dashinfo/", Method: "GET", Status: "ok",
					Expected: "JSON object containing trmm_version string",
					Observed: "required version field present",
				})
			}
		}
	}

	listProbes := []struct {
		path   string
		fields map[string]string
	}{
		{path: "/agents/", fields: map[string]string{"agent_id": "string", "hostname": "string"}},
		{path: "/clients/", fields: map[string]string{"id": "number", "name": "string"}},
		{path: "/clients/sites/", fields: map[string]string{"id": "number", "name": "string"}},
		{path: "/scripts/", fields: map[string]string{"id": "number", "name": "string"}},
	}
	for _, probe := range listProbes {
		query := url.Values(nil)
		if probe.path == "/agents/" {
			query = url.Values{"detail": []string{"false"}}
		}
		raw, err := s.api.Get(ctx, probe.path, query)
		if err != nil {
			report.Probes = append(report.Probes, failedCompatibilityProbe(probe.path, "JSON array of records with expected identifier/name fields", err))
			continue
		}
		observed, err := inspectListShape(raw, probe.fields)
		if err != nil {
			report.Probes = append(report.Probes, compatibilityProbeResult{
				Endpoint: probe.path, Method: "GET", Status: "failed",
				Category: "potential_drift",
				Expected: "JSON array; first record has expected identifier/name field types",
				Observed: err.Error(),
			})
			continue
		}
		report.Probes = append(report.Probes, compatibilityProbeResult{
			Endpoint: probe.path, Method: "GET", Status: "ok",
			Expected: "JSON array; first record has expected identifier/name field types",
			Observed: observed,
		})
	}

	report.Status = aggregateCompatibilityStatus(report.Probes, report.APIVersion)
	switch report.Status {
	case "potential_drift":
		report.NextStep = "Do not assume the upstream API changed based on one probe. Retry the affected read operation, compare the Tactical version and capture a sanitized diagnostic report. Ask the user to report reproducible findings to the trmm-mcp project maintainer."
	case "auth_or_permission":
		report.NextStep = "Check the API key owner and Tactical role/endpoint permissions. Authentication or permission failures are not evidence of API schema drift."
	case "wrong_api_base":
		report.NextStep = "The configured base URL appears to serve the Tactical web UI or HTML instead of the JSON API. Verify that tactical.base_url points to the API host. Do not include credentials in manual tests."
	case "unavailable":
		report.NextStep = "The compatibility check could not complete because of a network, proxy or server availability problem. Retry when the instance is reachable; do not report this as an API breaking change."
	case "unknown_version":
		report.NextStep = "The safe probes did not expose a recognizable API version. The response-shape checks are limited; investigate version metadata before drawing compatibility conclusions."
	}

	raw, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return nil, nil, fmt.Errorf("encode compatibility report: %w", err)
	}
	return s.respond(string(raw))
}

func decodeVersionValue(raw json.RawMessage) string {
	var value string
	if json.Unmarshal(raw, &value) == nil {
		return strings.TrimSpace(value)
	}
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" || trimmed == "{}" || trimmed == "[]" {
		return ""
	}
	return strings.Trim(trimmed, "\"")
}

func inspectListShape(raw json.RawMessage, required map[string]string) (string, error) {
	trimmed := strings.TrimSpace(string(raw))
	if !strings.HasPrefix(trimmed, "[") {
		return "", fmt.Errorf("expected JSON array, observed %s", jsonTopLevelType(raw))
	}
	var rows []json.RawMessage
	if err := json.Unmarshal(raw, &rows); err != nil {
		return "", fmt.Errorf("expected JSON array, response could not be decoded")
	}
	if len(rows) == 0 {
		return "valid JSON array; empty list, record fields not sampled", nil
	}
	var record map[string]json.RawMessage
	if err := json.Unmarshal(rows[0], &record); err != nil || record == nil {
		return "", fmt.Errorf("first array item was not a JSON object")
	}
	for field, wantType := range required {
		value, ok := record[field]
		if !ok {
			return "", fmt.Errorf("required field %q was missing from the sampled record", field)
		}
		if gotType := jsonValueType(value); gotType != wantType {
			return "", fmt.Errorf("field %q expected %s, observed %s", field, wantType, gotType)
		}
	}
	return fmt.Sprintf("valid JSON array; sampled first record has %d required fields", len(required)), nil
}

func jsonTopLevelType(raw json.RawMessage) string {
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return "invalid JSON"
	}
	switch value.(type) {
	case map[string]any:
		return "JSON object"
	case string:
		return "JSON string"
	case float64:
		return "JSON number"
	case bool:
		return "JSON boolean"
	case nil:
		return "null"
	default:
		return "non-array JSON value"
	}
}

func jsonValueType(raw json.RawMessage) string {
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return "invalid JSON"
	}
	switch value.(type) {
	case string:
		return "string"
	case float64:
		return "number"
	case bool:
		return "boolean"
	case map[string]any:
		return "object"
	case []any:
		return "array"
	case nil:
		return "null"
	default:
		return "unknown"
	}
}

func failedCompatibilityProbe(path, expected string, err error) compatibilityProbeResult {
	result := compatibilityProbeResult{
		Endpoint: path, Method: "GET", Status: "failed", Expected: expected,
	}
	var apiErr *trmm.APIError
	if errors.As(err, &apiErr) {
		result.HTTPStatus = apiErr.Status
		switch {
		case strings.Contains(strings.ToLower(apiErr.Message), "html instead of json"):
			result.Category = "wrong_api_base"
		case apiErr.Status == 401 || apiErr.Status == 403:
			result.Category = "auth_or_permission"
		case apiErr.Status == 404:
			result.Category = "potential_drift"
		case apiErr.Status >= 500:
			result.Category = "unavailable"
		default:
			result.Category = "request_error"
		}
	} else {
		result.Category = "unavailable"
	}
	return result
}

func aggregateCompatibilityStatus(probes []compatibilityProbeResult, apiVersion string) string {
	has := func(category string) bool {
		for _, probe := range probes {
			if probe.Category == category {
				return true
			}
		}
		return false
	}
	switch {
	case has("wrong_api_base"):
		return "wrong_api_base"
	case has("auth_or_permission"):
		return "auth_or_permission"
	case has("unavailable") || has("request_error"):
		return "unavailable"
	case has("potential_drift"):
		return "potential_drift"
	case strings.TrimSpace(apiVersion) == "":
		return "unknown_version"
	default:
		return "compatible"
	}
}
