package main

import "testing"

func TestSelectPermissionExplicitChoices(t *testing.T) {
	for _, choice := range []string{"read-only", "write-enabled"} {
		got, err := selectPermission("integrated", choice)
		if err != nil {
			t.Fatalf("%s: %v", choice, err)
		}
		if got != choice {
			t.Errorf("got %q, want %q", got, choice)
		}
	}
}

func TestSelectPermissionDefaultsToReadOnlyWhenPromptHasNoInput(t *testing.T) {
	got, err := selectPermission("integrated", "")
	if err != nil {
		t.Fatal(err)
	}
	if got != "read-only" {
		t.Fatalf("empty prompt response selected %q, want read-only", got)
	}
}

func TestSelectPermissionRejectsInvalidAndStandaloneOverrides(t *testing.T) {
	if _, err := selectPermission("integrated", "yes"); err == nil {
		t.Fatal("invalid permission should be rejected")
	}
	if _, err := selectPermission("standalone", "write-enabled"); err == nil {
		t.Fatal("standalone mode must not accept Tactical permission")
	}
	got, err := selectPermission("standalone", "")
	if err != nil || got != "not-applicable" {
		t.Fatalf("standalone result=%q err=%v", got, err)
	}
}
