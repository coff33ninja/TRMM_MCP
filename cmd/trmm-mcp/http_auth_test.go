package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestBearerAuth(t *testing.T) {
	called := false
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		called = true
		w.WriteHeader(http.StatusNoContent)
	})
	handler := bearerAuth(strings.Repeat("s", 32), next)

	t.Run("missing token", func(t *testing.T) {
		called = false
		r := httptest.NewRequest(http.MethodPost, "/mcp", nil)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != http.StatusUnauthorized || called {
			t.Fatalf("status=%d handler_called=%v", w.Code, called)
		}
	})

	t.Run("invalid token", func(t *testing.T) {
		called = false
		r := httptest.NewRequest(http.MethodPost, "/mcp", nil)
		r.Header.Set("Authorization", "Bearer wrong-token")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != http.StatusUnauthorized || called {
			t.Fatalf("status=%d handler_called=%v", w.Code, called)
		}
	})

	t.Run("valid token", func(t *testing.T) {
		called = false
		r := httptest.NewRequest(http.MethodPost, "/mcp", nil)
		r.Header.Set("Authorization", "Bearer "+strings.Repeat("s", 32))
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != http.StatusNoContent || !called {
			t.Fatalf("status=%d handler_called=%v", w.Code, called)
		}
	})
}

func TestBearerAuthEmptyTokenPassesThrough(t *testing.T) {
	called := false
	handler := bearerAuth("", http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/mcp", nil))
	if !called {
		t.Fatal("empty-token loopback handler should pass through")
	}
}
