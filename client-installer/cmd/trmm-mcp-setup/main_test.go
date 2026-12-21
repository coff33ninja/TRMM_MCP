package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestSelectPermissionExplicitChoices(t *testing.T) {
	for _, choice := range []string{"read-only", "write-enabled"} {
		got, err := selectPermissionWithIO("integrated", choice, false, strings.NewReader(""), &bytes.Buffer{})
		if err != nil {
			t.Fatalf("%s: %v", choice, err)
		}
		if got != choice {
			t.Errorf("got %q, want %q", got, choice)
		}
	}
}

func TestSelectPermissionRequiresExplicitChoiceWithoutTerminal(t *testing.T) {
	var output bytes.Buffer
	_, err := selectPermissionWithIO("integrated", "", false, strings.NewReader(""), &output)
	if err == nil || !strings.Contains(err.Error(), "explicit --permission") {
		t.Fatalf("expected non-interactive permission error, got %v", err)
	}
	if output.Len() != 0 {
		t.Fatalf("non-interactive permission check unexpectedly prompted: %q", output.String())
	}
}

func TestSelectPermissionDefaultsToReadOnlyOnInteractiveEmptyInput(t *testing.T) {
	var output bytes.Buffer
	got, err := selectPermissionWithIO("integrated", "", true, strings.NewReader(""), &output)
	if err != nil {
		t.Fatal(err)
	}
	if got != "read-only" {
		t.Fatalf("empty prompt response selected %q, want read-only", got)
	}
	if !strings.Contains(output.String(), "Tactical RMM permissions") {
		t.Fatalf("interactive prompt was not displayed: %q", output.String())
	}
}

func TestSelectPermissionRejectsInvalidAndStandaloneOverrides(t *testing.T) {
	if _, err := selectPermissionWithIO("integrated", "yes", false, strings.NewReader(""), &bytes.Buffer{}); err == nil {
		t.Fatal("invalid permission should be rejected")
	}
	if _, err := selectPermissionWithIO("standalone", "write-enabled", false, strings.NewReader(""), &bytes.Buffer{}); err == nil {
		t.Fatal("standalone mode must not accept Tactical permission")
	}
	got, err := selectPermissionWithIO("standalone", "", false, strings.NewReader(""), &bytes.Buffer{})
	if err != nil || got != "not-applicable" {
		t.Fatalf("standalone result=%q err=%v", got, err)
	}
}
