package main

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dicapower/noah/internal/mcpserver"
	"github.com/dicapower/noah/internal/secrets"
	"github.com/dicapower/noah/internal/store"
)

func testHandler(t *testing.T, token string) http.Handler {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "n.db"), store.Options{SecretPolicy: secrets.ParsePolicy("redact")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return httpHandler(mcpserver.New(mcpserver.Config{Store: st, Space: "global", Version: "test"}), token)
}

const initBody = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`

func post(h http.Handler, auth string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(initBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestServeRejectsMissingOrWrongToken(t *testing.T) {
	h := testHandler(t, strings.Repeat("s", 32))
	for _, auth := range []string{"", "Bearer nope", "Basic " + strings.Repeat("s", 32), strings.Repeat("s", 32)} {
		if rec := post(h, auth); rec.Code != http.StatusUnauthorized {
			t.Errorf("auth %q: got %d, want 401", auth, rec.Code)
		}
	}
}

func TestServeAcceptsRightToken(t *testing.T) {
	tok := strings.Repeat("s", 32)
	rec := post(testHandler(t, tok), "Bearer "+tok)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"noah"`) {
		t.Fatalf("got %d %s", rec.Code, rec.Body.String())
	}
}

func TestHealthzNeedsNoTokenAndRevealsNothing(t *testing.T) {
	rec := httptest.NewRecorder()
	testHandler(t, strings.Repeat("s", 32)).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "ok" {
		t.Fatalf("got %d %q", rec.Code, rec.Body.String())
	}
}

func TestServeRefusesWeakToken(t *testing.T) {
	t.Setenv("NOAH_TOKEN", "short")
	t.Setenv("NOAH_DB", filepath.Join(t.TempDir(), "n.db"))
	c := &cli{out: &strings.Builder{}, err: &strings.Builder{}}
	if err := c.serve([]string{"-addr", "127.0.0.1:0"}); err == nil || !strings.Contains(err.Error(), "NOAH_TOKEN") {
		t.Fatalf("want a NOAH_TOKEN error, got %v", err)
	}
}
