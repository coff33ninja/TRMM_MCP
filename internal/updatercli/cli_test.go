package updatercli

import (
	"strings"
	"testing"
)

func TestStageRequiresExplicitApprovalBeforeNetworkAccess(t *testing.T) {
	err := Run([]string{"stage"})
	if err == nil || !strings.Contains(err.Error(), "explicit --yes approval") {
		t.Fatalf("stage without approval error = %v, want explicit approval error", err)
	}
}

func TestRejectsUnknownCommand(t *testing.T) {
	err := Run([]string{"self-update"})
	if err == nil || !strings.Contains(err.Error(), "usage: trmm-mcp update") {
		t.Fatalf("unknown command error = %v, want usage error", err)
	}
}
