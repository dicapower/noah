package main

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/mark3labs/mcp-go/server"

	"github.com/dicapower/noah/internal/mcpserver"
	"github.com/dicapower/noah/internal/memory"
)

// minTokenLen keeps a guessable token from protecting a whole memory store.
const minTokenLen = 24

// serve runs the same six tools over HTTP for agents that cannot launch noah
// themselves (containers, other machines). It is opt-in: no other command opens
// a port, and without NOAH_TOKEN it refuses to start.
func (c *cli) serve(args []string) error {
	fs := c.flags("serve")
	addr := fs.String("addr", ":8080", "address to listen on")
	space := fs.String("space", "global", "space for tools that do not pass one")
	if _, err := parse(fs, args); err != nil {
		return err
	}
	token := strings.TrimSpace(os.Getenv("NOAH_TOKEN"))
	if len(token) < minTokenLen {
		return fmt.Errorf("set NOAH_TOKEN to a secret of at least %d characters (for example: openssl rand -hex 32)", minTokenLen)
	}
	sp, err := memory.NormalizeSpace(*space)
	if err != nil {
		return err
	}
	st, err := openStore()
	if err != nil {
		return err
	}
	defer st.Close()

	mcpSrv := mcpserver.New(mcpserver.Config{Store: st, Space: sp, Version: currentVersion()})
	srv := &http.Server{
		Addr:              *addr,
		Handler:           httpHandler(mcpSrv, token),
		ReadHeaderTimeout: 10 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	fmt.Fprintf(c.err, "noah %s serving MCP on %s/mcp (default space %q)\n", currentVersion(), *addr, sp)

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdown); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// httpHandler serves /mcp behind a bearer token and /healthz without one
// (it reveals nothing but that the process is up).
func httpHandler(mcpSrv *server.MCPServer, token string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		fmt.Fprintln(w, "ok")
	})
	mux.Handle("/mcp", bearer(token, server.NewStreamableHTTPServer(mcpSrv, server.WithEndpointPath("/mcp"))))
	return mux
}

// bearer compares digests so the check takes the same time wherever a wrong
// token differs from the right one.
func bearer(token string, next http.Handler) http.Handler {
	want := sha256.Sum256([]byte(token))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		sum := sha256.Sum256([]byte(got))
		if !ok || subtle.ConstantTimeCompare(sum[:], want[:]) != 1 {
			w.Header().Set("WWW-Authenticate", `Bearer realm="noah"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}
