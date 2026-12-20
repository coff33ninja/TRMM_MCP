package server

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	writeApprovalInputID = "write_approval"
	writeApprovalTTL     = 5 * time.Minute
)

type writeConfirmation struct {
	keyErr error
	key    []byte
	mu     sync.Mutex
	used   map[string]time.Time
}

type writeApprovalState struct {
	Version     int    `json:"v"`
	Tool        string `json:"tool"`
	Session     string `json:"session"`
	Arguments   string `json:"arguments"`
	Message     string `json:"message"`
	ExpiresUnix int64  `json:"expires"`
	Nonce       string `json:"nonce"`
}

func newWriteConfirmation() writeConfirmation {
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return writeConfirmation{keyErr: fmt.Errorf("create write-confirmation key: %w", err)}
	}
	return writeConfirmation{key: key, used: make(map[string]time.Time)}
}

func (c *writeConfirmation) require(req *mcp.CallToolRequest, message string) (*mcp.CallToolResult, error) {
	if req == nil || req.Session == nil {
		return nil, fmt.Errorf("explicit user confirmation is required, but no MCP client session is available; operation was not executed")
	}
	if c.keyErr != nil {
		return nil, fmt.Errorf("write confirmation is unavailable; operation was not executed: %w", c.keyErr)
	}

	if req.Params.RequestState == "" {
		if len(req.Params.InputResponses) != 0 {
			return nil, fmt.Errorf("unexpected write-confirmation response without request state")
		}
		state, err := c.newState(req, message)
		if err != nil {
			return nil, err
		}
		token, err := c.sign(state)
		if err != nil {
			return nil, err
		}
		return &mcp.CallToolResult{
			InputRequests: mcp.InputRequestMap{
				writeApprovalInputID: &mcp.ElicitParams{
					Mode:    "form",
					Message: message + "\n\nApprove this exact operation to continue.",
					RequestedSchema: map[string]any{
						"type": "object",
						"properties": map[string]any{
							"approved": map[string]any{
								"type":  "boolean",
								"title": "I approve this operation",
							},
						},
						"required":             []string{"approved"},
						"additionalProperties": false,
					},
				},
			},
			RequestState: token,
		}, nil
	}

	state, err := c.verify(req.Params.RequestState, req, message)
	if err != nil {
		return nil, err
	}
	if len(req.Params.InputResponses) != 1 {
		return nil, fmt.Errorf("write confirmation response is missing or invalid; operation was not executed")
	}
	response, ok := req.Params.InputResponses[writeApprovalInputID].(*mcp.ElicitResult)
	if !ok || response == nil {
		return nil, fmt.Errorf("write confirmation response is missing or invalid; operation was not executed")
	}
	if response.Action != "accept" {
		return nil, fmt.Errorf("write operation was not approved (action %q)", response.Action)
	}
	if approved, ok := response.Content["approved"].(bool); !ok || !approved {
		return nil, fmt.Errorf("write operation was not approved")
	}
	if !c.consume(state.Nonce, time.Unix(state.ExpiresUnix, 0)) {
		return nil, fmt.Errorf("write confirmation has already been used or expired; operation was not executed")
	}
	return nil, nil
}

func (c *writeConfirmation) newState(req *mcp.CallToolRequest, message string) (writeApprovalState, error) {
	arguments, err := canonicalJSON(req.Params.Arguments)
	if err != nil {
		return writeApprovalState{}, fmt.Errorf("encode write request for confirmation: %w", err)
	}
	nonce := make([]byte, 24)
	if _, err := rand.Read(nonce); err != nil {
		return writeApprovalState{}, fmt.Errorf("create write-confirmation nonce: %w", err)
	}
	argumentHash := sha256.Sum256(arguments)
	messageHash := sha256.Sum256([]byte(message))
	return writeApprovalState{
		Version:     1,
		Tool:        req.Params.Name,
		Session:     req.Session.ID(),
		Arguments:   base64.RawURLEncoding.EncodeToString(argumentHash[:]),
		Message:     base64.RawURLEncoding.EncodeToString(messageHash[:]),
		ExpiresUnix: time.Now().Add(writeApprovalTTL).Unix(),
		Nonce:       base64.RawURLEncoding.EncodeToString(nonce),
	}, nil
}

func (c *writeConfirmation) sign(state writeApprovalState) (string, error) {
	payload, err := json.Marshal(state)
	if err != nil {
		return "", fmt.Errorf("encode write-confirmation state: %w", err)
	}
	mac := hmac.New(sha256.New, c.key)
	if _, err := mac.Write(payload); err != nil {
		return "", fmt.Errorf("sign write-confirmation state: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(payload) + "." +
		base64.RawURLEncoding.EncodeToString(mac.Sum(nil)), nil
}

func (c *writeConfirmation) verify(token string, req *mcp.CallToolRequest, message string) (writeApprovalState, error) {
	payloadPart, signaturePart, ok := strings.Cut(token, ".")
	if !ok || strings.Contains(signaturePart, ".") {
		return writeApprovalState{}, fmt.Errorf("invalid write-confirmation state; operation was not executed")
	}
	payload, err := base64.RawURLEncoding.DecodeString(payloadPart)
	if err != nil {
		return writeApprovalState{}, fmt.Errorf("invalid write-confirmation state; operation was not executed")
	}
	signature, err := base64.RawURLEncoding.DecodeString(signaturePart)
	if err != nil {
		return writeApprovalState{}, fmt.Errorf("invalid write-confirmation state; operation was not executed")
	}
	mac := hmac.New(sha256.New, c.key)
	if _, err := mac.Write(payload); err != nil {
		return writeApprovalState{}, fmt.Errorf("verify write-confirmation state: %w", err)
	}
	if !hmac.Equal(signature, mac.Sum(nil)) {
		return writeApprovalState{}, fmt.Errorf("invalid write-confirmation state; operation was not executed")
	}

	var state writeApprovalState
	if err := json.Unmarshal(payload, &state); err != nil {
		return writeApprovalState{}, fmt.Errorf("invalid write-confirmation state; operation was not executed")
	}
	arguments, err := canonicalJSON(req.Params.Arguments)
	if err != nil {
		return writeApprovalState{}, fmt.Errorf("encode write request for confirmation: %w", err)
	}
	argumentHash := sha256.Sum256(arguments)
	messageHash := sha256.Sum256([]byte(message))
	if state.Version != 1 ||
		state.Tool != req.Params.Name ||
		state.Session != req.Session.ID() ||
		state.Arguments != base64.RawURLEncoding.EncodeToString(argumentHash[:]) ||
		state.Message != base64.RawURLEncoding.EncodeToString(messageHash[:]) ||
		state.Nonce == "" ||
		state.ExpiresUnix <= time.Now().Unix() {
		return writeApprovalState{}, fmt.Errorf("write-confirmation state does not match this operation or has expired; operation was not executed")
	}
	return state, nil
}

func (c *writeConfirmation) consume(nonce string, expires time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	now := time.Now()
	for usedNonce, usedExpiry := range c.used {
		if !now.Before(usedExpiry) {
			delete(c.used, usedNonce)
		}
	}
	if _, exists := c.used[nonce]; exists {
		return false
	}
	c.used[nonce] = expires
	return true
}

func canonicalJSON(raw json.RawMessage) ([]byte, error) {
	var value any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&value); err != nil {
		return nil, err
	}
	return json.Marshal(value)
}
