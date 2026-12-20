// Package trmm is a small typed client for the Tactical RMM REST API.
//
// Authentication uses the X-API-KEY header. Endpoints live at the API root
// (https://api.example.com/agents/) and every path keeps its trailing slash.
package trmm

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	maxResponseBytes      = 64 << 20
	maxConcurrentRequests = 4
)

// Options configures a Client.
type Options struct {
	BaseURL            string
	APIKey             string
	Timeout            time.Duration
	InsecureSkipVerify bool
	AllowInsecureHTTP  bool
	UserAgent          string
}

// Client talks to one Tactical RMM instance.
type Client struct {
	baseURL   string
	apiKey    string
	hc        *http.Client
	timeout   time.Duration
	userAgent string
	requests  chan struct{}
}

// New validates the options and builds a client.
func New(opts Options) (*Client, error) {
	base := strings.TrimSpace(opts.BaseURL)
	if base == "" {
		return nil, errors.New("tactical RMM base URL is empty")
	}
	u, err := url.Parse(base)
	if err != nil {
		return nil, fmt.Errorf("invalid base URL %q: %w", base, err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, fmt.Errorf("base URL %q must start with http:// or https://", base)
	}
	if u.Scheme == "http" && !opts.AllowInsecureHTTP {
		return nil, fmt.Errorf("base URL %q uses plaintext HTTP; set tactical.allow_insecure_http = true only on a trusted network", base)
	}
	if u.Host == "" {
		return nil, fmt.Errorf("base URL %q has no host", base)
	}
	if strings.TrimSpace(opts.APIKey) == "" {
		return nil, errors.New("tactical RMM API key is empty")
	}

	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.MaxIdleConnsPerHost = 8
	if opts.InsecureSkipVerify {
		cfg := tr.TLSClientConfig
		if cfg == nil {
			cfg = &tls.Config{MinVersion: tls.VersionTLS12}
		} else {
			cfg = cfg.Clone()
		}
		// Explicit opt-in for self-signed RMM installs; see config comment.
		cfg.InsecureSkipVerify = true //nolint:gosec
		tr.TLSClientConfig = cfg
	}

	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 2 * time.Minute
	}
	ua := strings.TrimSpace(opts.UserAgent)
	if ua == "" {
		ua = "trmm-mcp"
	}

	return &Client{
		baseURL: strings.TrimRight(base, "/"),
		apiKey:  strings.TrimSpace(opts.APIKey),
		hc: &http.Client{
			Transport: tr,
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		timeout:   timeout,
		userAgent: ua,
		requests:  make(chan struct{}, maxConcurrentRequests),
	}, nil
}

// BaseURL is the configured API root.
func (c *Client) BaseURL() string { return c.baseURL }

// APIError is returned for non-2xx responses.
type APIError struct {
	Method  string
	Path    string
	Status  int
	Message string
	Body    string
}

func (e *APIError) Error() string {
	msg := strings.TrimSpace(e.Message)
	if msg == "" {
		msg = http.StatusText(e.Status)
	}
	return fmt.Sprintf("Tactical RMM API %s %s returned %d: %s", e.Method, e.Path, e.Status, msg)
}

func (c *Client) endpoint(path string, q url.Values) string {
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	s := c.baseURL + path
	if len(q) > 0 {
		s += "?" + q.Encode()
	}
	return s
}

// Do performs a request and returns the raw JSON body. A per-call context
// deadline wins; otherwise the configured timeout applies.
func (c *Client) Do(ctx context.Context, method, path string, q url.Values, body any) (json.RawMessage, error) {
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, c.timeout)
		defer cancel()
	}

	var payload io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("encode request body: %w", err)
		}
		payload = bytes.NewReader(encoded)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.endpoint(path, q), payload)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("X-API-KEY", c.apiKey)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", c.userAgent)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	select {
	case c.requests <- struct{}{}:
		defer func() { <-c.requests }()
	case <-ctx.Done():
		return nil, fmt.Errorf("wait for a Tactical RMM request slot: %w", ctx.Err())
	}

	resp, err := c.hc.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, fmt.Errorf("Tactical RMM did not answer %s %s before the deadline", method, path)
		}
		return nil, fmt.Errorf("request %s %s failed: %w", method, path, err)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read response for %s %s: %w", method, path, err)
	}
	if len(data) > maxResponseBytes {
		return nil, fmt.Errorf("response for %s %s exceeded %d bytes", method, path, maxResponseBytes)
	}

	contentType := resp.Header.Get("Content-Type")
	if strings.Contains(strings.ToLower(contentType), "text/html") {
		return nil, &APIError{
			Method: method,
			Path:   path,
			Status: resp.StatusCode,
			Message: "the server answered with HTML instead of JSON; tactical.base_url is probably the RMM web UI. " +
				"Use the API host (usually https://api.<your-domain>)",
		}
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := errorMessage(data)
		if resp.StatusCode == http.StatusBadRequest && strings.Contains(msg, "Unable to contact the agent") {
			msg += " (Tactical could not reach the agent over NATS: the machine may be offline, restarting, or its agent service stopped)"
		}
		return nil, &APIError{
			Method:  method,
			Path:    path,
			Status:  resp.StatusCode,
			Message: msg,
			Body:    clip(string(data), 2000),
		}
	}

	if len(bytes.TrimSpace(data)) == 0 {
		data = []byte("null")
	}
	return data, nil
}

// Get performs a GET request.
func (c *Client) Get(ctx context.Context, path string, q url.Values) (json.RawMessage, error) {
	return c.Do(ctx, http.MethodGet, path, q, nil)
}

// Post performs a POST request with a JSON body.
func (c *Client) Post(ctx context.Context, path string, body any) (json.RawMessage, error) {
	return c.Do(ctx, http.MethodPost, path, nil, body)
}

// Patch performs a PATCH request with a JSON body.
func (c *Client) Patch(ctx context.Context, path string, body any) (json.RawMessage, error) {
	return c.Do(ctx, http.MethodPatch, path, nil, body)
}

// Delete performs a DELETE request.
func (c *Client) Delete(ctx context.Context, path string) (json.RawMessage, error) {
	return c.Do(ctx, http.MethodDelete, path, nil, nil)
}

// Ping checks connectivity and authentication by reading the server version.
func (c *Client) Ping(ctx context.Context) (string, error) {
	raw, err := c.Get(ctx, "/core/version/", nil)
	if err != nil {
		return "", err
	}
	var v string
	if err := json.Unmarshal(raw, &v); err != nil {
		return strings.TrimSpace(string(raw)), nil
	}
	return v, nil
}

func errorMessage(data []byte) string {
	var envelope struct {
		Error  string `json:"error"`
		Detail string `json:"detail"`
	}
	if err := json.Unmarshal(data, &envelope); err == nil {
		if strings.TrimSpace(envelope.Error) != "" {
			return envelope.Error
		}
		if strings.TrimSpace(envelope.Detail) != "" {
			return envelope.Detail
		}
	}
	var s string
	if err := json.Unmarshal(data, &s); err == nil && strings.TrimSpace(s) != "" {
		return s
	}
	return clip(strings.TrimSpace(string(data)), 500)
}

func clip(s string, n int) string {
	if n <= 0 || len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
