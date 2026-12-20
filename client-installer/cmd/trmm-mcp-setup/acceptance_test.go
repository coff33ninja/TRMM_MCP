package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestInstallerAcknowledgementsRequireBothAcceptances(t *testing.T) {
	var output bytes.Buffer
	err := requireInstallerAcknowledgements(false, false, false, strings.NewReader(""), &output)
	if err == nil || !strings.Contains(err.Error(), "--accept-license") || !strings.Contains(err.Error(), "--acknowledge-notice") {
		t.Fatalf("expected explicit non-interactive acknowledgement requirement, got %v", err)
	}
}

func TestInstallerAcknowledgementsInteractiveReview(t *testing.T) {
	var output bytes.Buffer
	err := requireInstallerAcknowledgements(false, false, true, strings.NewReader("ACCEPT\nACKNOWLEDGE\n"), &output)
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{"MIT LICENSE", "MIT License", "PROJECT AND INSTALLER NOTICE", "independent community project"} {
		if !strings.Contains(output.String(), expected) {
			t.Errorf("acceptance prompt did not display %q", expected)
		}
	}
}

func TestInstallerAcknowledgementsDeclineStops(t *testing.T) {
	var output bytes.Buffer
	if err := requireInstallerAcknowledgements(false, false, true, strings.NewReader("no\n"), &output); err == nil || !strings.Contains(err.Error(), "not accepted") {
		t.Fatalf("declined license should stop apply, got %v", err)
	}
	output.Reset()
	if err := requireInstallerAcknowledgements(true, false, true, strings.NewReader("no\n"), &output); err == nil || !strings.Contains(err.Error(), "not acknowledged") {
		t.Fatalf("declined project notice should stop apply, got %v", err)
	}
}

func TestInstallerMenuDocumentsAreAvailable(t *testing.T) {
	for _, document := range installerDocuments {
		if _, err := readInstallerDocument(document.path); err != nil {
			t.Errorf("%s (%s): %v", document.title, document.path, err)
		}
	}
}
