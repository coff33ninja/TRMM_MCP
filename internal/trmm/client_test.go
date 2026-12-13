package trmm

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func newTestClient(t *testing.T, h http.Handler) *Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	c, err := New(Options{BaseURL: srv.URL, APIKey: "test-key", Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestGetSetsHeadersAndKeepsTrailingSlash(t *testing.T) {
	var gotPath, gotKey, gotUA string
	c := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotKey = r.Header.Get("X-API-KEY")
		gotUA = r.Header.Get("User-Agent")
		_, _ = io.WriteString(w, `{"ok":true}`)
	}))

	raw, err := c.Get(context.Background(), "/agents/", nil)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if string(raw) != `{"ok":true}` {
		t.Fatalf("body = %s", raw)
	}
	if gotPath != "/agents/" {
		t.Fatalf("path = %q", gotPath)
	}
	if gotKey != "test-key" {
		t.Fatalf("api key header = %q", gotKey)
	}
	if gotUA != "trmm-mcp" {
		t.Fatalf("user agent = %q", gotUA)
	}
}

func TestPostSendsJSON(t *testing.T) {
	var body map[string]any
	c := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s", r.Method)
		}
		if ct := r.Header.Get("Content-Type"); ct != "application/json" {
			t.Errorf("content type = %q", ct)
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		_, _ = io.WriteString(w, `"ok"`)
	}))

	if _, err := c.Post(context.Background(), "/agents/x/cmd/", map[string]any{"cmd": "whoami"}); err != nil {
		t.Fatalf("Post: %v", err)
	}
	if body["cmd"] != "whoami" {
		t.Fatalf("body = %v", body)
	}
}

func TestAPIErrorMapsDetail(t *testing.T) {
	c := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `{"detail":"Not found."}`)
	}))

	_, err := c.Get(context.Background(), "/agents/nope/", nil)
	if err == nil {
		t.Fatal("expected an error")
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("error type = %T", err)
	}
	if apiErr.Status != http.StatusNotFound {
		t.Fatalf("status = %d", apiErr.Status)
	}
	if !strings.Contains(err.Error(), "Not found.") {
		t.Fatalf("message = %v", err)
	}
}

func TestHTMLResponseIsRejected(t *testing.T) {
	c := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, "<!doctype html><html></html>")
	}))

	_, err := c.Get(context.Background(), "/agents/", nil)
	if err == nil || !strings.Contains(err.Error(), "API host") {
		t.Fatalf("expected an HTML hint, got %v", err)
	}
}

func TestEmptyBodyBecomesNull(t *testing.T) {
	c := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	raw, err := c.Get(context.Background(), "/tasks/1/run/", nil)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if string(raw) != "null" {
		t.Fatalf("body = %q", raw)
	}
}

func TestPing(t *testing.T) {
	c := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/core/version/" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = io.WriteString(w, `"1.6.1"`)
	}))
	version, err := c.Ping(context.Background())
	if err != nil {
		t.Fatalf("Ping: %v", err)
	}
	if version != "1.6.1" {
		t.Fatalf("version = %q", version)
	}
}

func TestNewRejectsBadOptions(t *testing.T) {
	if _, err := New(Options{BaseURL: "", APIKey: "k"}); err == nil {
		t.Fatal("expected an error for an empty base URL")
	}
	if _, err := New(Options{BaseURL: "ftp://example.com", APIKey: "k"}); err == nil {
		t.Fatal("expected an error for a non-http scheme")
	}
	if _, err := New(Options{BaseURL: "https://example.com", APIKey: ""}); err == nil {
		t.Fatal("expected an error for an empty API key")
	}
}
