package trmm

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func newTestClient(t *testing.T, h http.Handler) *Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	c, err := New(Options{BaseURL: srv.URL, APIKey: "test-key", Timeout: 5 * time.Second, AllowInsecureHTTP: true})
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

func TestRedirectDoesNotForwardAPIKey(t *testing.T) {
	var destinationKey string
	destination := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		destinationKey = r.Header.Get("X-API-KEY")
		_, _ = io.WriteString(w, `{"unexpected":true}`)
	}))
	defer destination.Close()

	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, destination.URL+"/capture", http.StatusFound)
	}))
	defer source.Close()

	c, err := New(Options{BaseURL: source.URL, APIKey: "sensitive-test-key", Timeout: 5 * time.Second, AllowInsecureHTTP: true})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Get(context.Background(), "/agents/", nil)
	if err == nil {
		t.Fatal("expected redirect response to be returned as an API error")
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Status != http.StatusFound {
		t.Fatalf("expected HTTP 302 APIError, got %T: %v", err, err)
	}
	if destinationKey != "" {
		t.Fatalf("API key leaked to redirect destination: %q", destinationKey)
	}
}

func TestNewRequiresExplicitOptInForPlainHTTP(t *testing.T) {
	_, err := New(Options{BaseURL: "http://api.example.com", APIKey: "test-key"})
	if err == nil || !strings.Contains(err.Error(), "allow_insecure_http") {
		t.Fatalf("expected plaintext HTTP to require explicit opt-in, got %v", err)
	}

	if _, err := New(Options{
		BaseURL:           "http://api.example.com",
		APIKey:            "test-key",
		AllowInsecureHTTP: true,
	}); err != nil {
		t.Fatalf("explicit plaintext HTTP opt-in should work: %v", err)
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

func TestAllNon2xxStatusesAreErrors(t *testing.T) {
	for _, status := range []int{http.StatusFound, http.StatusNotModified} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			c := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				if status == http.StatusFound {
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(status)
					_, _ = io.WriteString(w, `{"detail":"redirect response"}`)
					return
				}
				w.WriteHeader(status)
			}))

			_, err := c.Get(context.Background(), "/agents/", nil)
			var apiErr *APIError
			if !errors.As(err, &apiErr) || apiErr.Status != status {
				t.Fatalf("expected APIError status %d, got %T: %v", status, err, err)
			}
		})
	}
}

func TestConcurrentRequestsAreBounded(t *testing.T) {
	var active atomic.Int32
	var maximum atomic.Int32
	started := make(chan struct{}, maxConcurrentRequests+3)
	release := make(chan struct{})
	var releaseOnce sync.Once
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		current := active.Add(1)
		for {
			observed := maximum.Load()
			if current <= observed || maximum.CompareAndSwap(observed, current) {
				break
			}
		}
		started <- struct{}{}
		select {
		case <-release:
		case <-r.Context().Done():
		}
		active.Add(-1)
		_, _ = io.WriteString(w, `{"ok":true}`)
	}))
	t.Cleanup(server.Close)

	client, err := New(Options{
		BaseURL:           server.URL,
		APIKey:            "test-key",
		Timeout:           5 * time.Second,
		AllowInsecureHTTP: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	for i := 0; i < cap(started); i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := client.Get(context.Background(), "/agents/", nil); err != nil {
				t.Errorf("Get: %v", err)
			}
		}()
	}
	t.Cleanup(func() {
		releaseOnce.Do(func() { close(release) })
		wg.Wait()
	})

	for i := 0; i < maxConcurrentRequests; i++ {
		select {
		case <-started:
		case <-time.After(time.Second):
			t.Fatal("timed out waiting for concurrent request")
		}
	}
	select {
	case <-started:
		t.Fatal("request limit allowed too many concurrent responses")
	case <-time.After(100 * time.Millisecond):
	}
	releaseOnce.Do(func() { close(release) })
	wg.Wait()

	if got := maximum.Load(); got > maxConcurrentRequests {
		t.Fatalf("maximum concurrent requests = %d, want at most %d", got, maxConcurrentRequests)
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

func TestAgentUnreachableHint(t *testing.T) {
	c := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `"Unable to contact the agent"`)
	}))
	_, err := c.Get(context.Background(), "/agents/x/processes/", nil)
	if err == nil || !strings.Contains(err.Error(), "NATS") {
		t.Fatalf("expected a NATS hint, got %v", err)
	}
}

func TestProcessDecodesMixedNumberTypes(t *testing.T) {
	body := `[{"name":"a.exe","pid":1,"membytes":1024,"cpu_percent":"2.5"},{"name":"b.exe","pid":2,"cpu_percent":0.5}]`
	var procs []Process
	if err := json.Unmarshal([]byte(body), &procs); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if procs[0].CPUPercent.Float64() != 2.5 {
		t.Fatalf("string cpu = %v", procs[0].CPUPercent)
	}
	if procs[1].CPUPercent.Float64() != 0.5 {
		t.Fatalf("number cpu = %v", procs[1].CPUPercent)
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
