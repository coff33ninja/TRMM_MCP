package trmm

import (
	"fmt"
	"strconv"
	"strings"
)

// The structs below cover the fields trmm-mcp renders. Tactical RMM returns
// more fields; unknown ones are ignored and can be reached with trmm_api_get.

// FlexFloat accepts both JSON numbers and numeric strings. Tactical mixes the
// two between endpoints (processes report cpu_percent as "0.0", for example).
type FlexFloat float64

// UnmarshalJSON implements json.Unmarshaler.
func (f *FlexFloat) UnmarshalJSON(data []byte) error {
	s := strings.TrimSpace(string(data))
	if s == "" || s == "null" {
		*f = 0
		return nil
	}
	s = strings.Trim(s, `"`)
	if s == "" {
		*f = 0
		return nil
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return fmt.Errorf("expected a number, got %s", string(data))
	}
	*f = FlexFloat(v)
	return nil
}

// Float64 returns the underlying value.
func (f FlexFloat) Float64() float64 { return float64(f) }

// Agent is one row of GET /agents/ (AgentTableSerializer).
type Agent struct {
	AgentID             string       `json:"agent_id"`
	Hostname            string       `json:"hostname"`
	ClientName          string       `json:"client_name"`
	SiteName            string       `json:"site_name"`
	MonitoringType      string       `json:"monitoring_type"`
	Description         string       `json:"description"`
	Status              string       `json:"status"`
	LastSeen            string       `json:"last_seen"`
	Plat                string       `json:"plat"`
	GoArch              string       `json:"goarch"`
	OperatingSystem     string       `json:"operating_system"`
	Version             string       `json:"version"`
	LoggedUsername      string       `json:"logged_username"`
	NeedsReboot         bool         `json:"needs_reboot"`
	PendingActionsCount int          `json:"pending_actions_count"`
	MaintenanceMode     bool         `json:"maintenance_mode"`
	HasPatchesPending   bool         `json:"has_patches_pending"`
	Checks              CheckSummary `json:"checks"`
}

// CheckSummary is the check rollup embedded in agent rows.
type CheckSummary struct {
	Total            int  `json:"total"`
	Passing          int  `json:"passing"`
	Failing          int  `json:"failing"`
	Warning          int  `json:"warning"`
	Info             int  `json:"info"`
	HasFailingChecks bool `json:"has_failing_checks"`
}

// RMMClient is one row of GET /clients/.
type RMMClient struct {
	ID              int    `json:"id"`
	Name            string `json:"name"`
	AgentCount      int    `json:"agent_count"`
	MaintenanceMode bool   `json:"maintenance_mode"`
	Sites           []Site `json:"sites"`
}

// Site is one row of GET /clients/sites/ (also embedded in Client).
type Site struct {
	ID              int    `json:"id"`
	Name            string `json:"name"`
	Client          int    `json:"client"`
	ClientName      string `json:"client_name"`
	AgentCount      int    `json:"agent_count"`
	MaintenanceMode bool   `json:"maintenance_mode"`
}

// Script is a Tactical script definition. ScriptBody is only present on the
// detail endpoint.
type Script struct {
	ID                 int      `json:"id"`
	Name               string   `json:"name"`
	Description        string   `json:"description"`
	ScriptType         string   `json:"script_type"`
	Shell              string   `json:"shell"`
	Args               []string `json:"args"`
	Category           string   `json:"category"`
	Favorite           bool     `json:"favorite"`
	DefaultTimeout     int      `json:"default_timeout"`
	Syntax             string   `json:"syntax"`
	Filename           string   `json:"filename"`
	Hidden             bool     `json:"hidden"`
	SupportedPlatforms []string `json:"supported_platforms"`
	RunAsUser          bool     `json:"run_as_user"`
	EnvVars            []string `json:"env_vars"`
	ScriptBody         string   `json:"script_body"`
	ScriptHash         string   `json:"script_hash"`
}

// Alert is one row of the PATCH /alerts/ listing.
type Alert struct {
	ID        int    `json:"id"`
	Message   string `json:"message"`
	Severity  string `json:"severity"`
	AlertTime string `json:"alert_time"`
	Hostname  string `json:"hostname"`
	AgentID   string `json:"agent_id"`
	Client    string `json:"client"`
	Site      string `json:"site"`
	Resolved  bool   `json:"resolved"`
	Snoozed   bool   `json:"snoozed"`
	Hidden    bool   `json:"hidden"`
}

// Process is one row of GET /agents/{id}/processes/.
type Process struct {
	Name       string    `json:"name"`
	PID        int       `json:"pid"`
	MemBytes   int64     `json:"membytes"`
	Username   string    `json:"username"`
	CPUPercent FlexFloat `json:"cpu_percent"`
}

// Service is one row of GET /services/{agent_id}/.
type Service struct {
	Name        string `json:"name"`
	Status      string `json:"status"`
	DisplayName string `json:"display_name"`
	BinPath     string `json:"binpath"`
	Username    string `json:"username"`
	PID         int    `json:"pid"`
	StartType   string `json:"start_type"`
}

// Software is one row of the software inventory.
type Software struct {
	Name        string `json:"name"`
	Version     string `json:"version"`
	Publisher   string `json:"publisher"`
	Size        string `json:"size"`
	InstallDate string `json:"install_date"`
}

// SoftwareInventory is the GET /software/{agent_id}/ envelope.
type SoftwareInventory struct {
	ID       int        `json:"id"`
	Software []Software `json:"software"`
}

// WinUpdate is one row of GET /winupdate/{agent_id}/.
type WinUpdate struct {
	ID            int      `json:"id"`
	KB            string   `json:"kb"`
	Title         string   `json:"title"`
	Severity      string   `json:"severity"`
	Installed     bool     `json:"installed"`
	Downloaded    bool     `json:"downloaded"`
	DateInstalled string   `json:"date_installed"`
	Action        string   `json:"action"`
	Result        string   `json:"result"`
	Categories    []string `json:"categories"`
}

// EventLogEntry is one row of GET /agents/{id}/eventlog/{logtype}/{days}/.
type EventLogEntry struct {
	Source    string `json:"source"`
	EventType string `json:"eventType"`
	EventID   int    `json:"eventID"`
	Message   string `json:"message"`
	Time      string `json:"time"`
	UID       int    `json:"uid"`
}
