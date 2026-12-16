package main

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/dicapower/noah/internal/hook"
	"github.com/dicapower/noah/internal/store"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/dicapower/noah/internal/memory"
)

// setupAgents are the agents whose configuration `noah setup` can describe.
var setupAgents = []string{"claude-code", "cursor", "codex", "opencode", "gemini", "windsurf", "copilot"}

// printJSON prints a stdio MCP entry under the given top-level key.
func (c *cli) printJSON(name, where, key, bin string, typed bool) {
	entry := map[string]any{"command": bin, "args": []string{"mcp"}}
	if typed {
		entry["type"] = "stdio"
	}
	cfg, _ := json.MarshalIndent(map[string]any{key: map[string]any{"noah": entry}}, "   ", "  ")
	fmt.Fprintf(c.out, "%s\n\n%s\n\n   %s\n", name, where, cfg)
}

// setup prints how to connect an agent. It never edits the user's agent
// configuration: that is the user's file.
func (c *cli) setup(args []string) error {
	agent := "claude-code"
	if len(args) > 0 {
		agent = strings.ToLower(args[0])
	}
	bin, _ := os.Executable()
	if bin == "" {
		bin = "noah"
	}
	switch agent {
	case "claude-code", "claude":
		fmt.Fprintf(c.out, `Claude Code

1) Register the MCP server (once):

   claude mcp add noah --scope user -- %s mcp

2) Recommended: load the memory protocol and recent memories whenever a session starts,
   resumes, is cleared or is compacted. Add to ~/.claude/settings.json:

   {
     "hooks": {
       "SessionStart": [
         { "hooks": [ { "type": "command", "command": "%s hook session-start" } ] }
       ]
     }
   }

3) Optional: after substantial work with nothing saved, ask the agent once per session to
   save what it learned. Add inside "hooks" next to SessionStart:

       "Stop": [
         { "hooks": [ { "type": "command", "command": "%s hook stop" } ] }
       ]
`, bin, bin, bin)
	case "cursor":
		c.printJSON("Cursor", "Add to ~/.cursor/mcp.json (or .cursor/mcp.json in a project):", "mcpServers", bin, false)
	case "codex":
		fmt.Fprintf(c.out, `Codex CLI

Register the MCP server (once):

   codex mcp add noah -- %s mcp

or add to ~/.codex/config.toml:

   [mcp_servers.noah]
   command = %q
   args = ["mcp"]
`, bin, bin)
	case "opencode":
		cfg, _ := json.MarshalIndent(map[string]any{"mcp": map[string]any{"noah": map[string]any{"type": "local", "command": []string{bin, "mcp"}, "enabled": true}}}, "   ", "  ")
		fmt.Fprintf(c.out, "OpenCode\n\nAdd to ~/.config/opencode/opencode.json (or opencode.json in a project):\n\n   %s\n", cfg)
	case "gemini", "gemini-cli":
		c.printJSON("Gemini CLI", "Add to ~/.gemini/settings.json (or .gemini/settings.json in a project):", "mcpServers", bin, false)
	case "windsurf":
		c.printJSON("Windsurf", "Add to ~/.codeium/windsurf/mcp_config.json:", "mcpServers", bin, false)
	case "copilot", "vscode":
		c.printJSON("GitHub Copilot in VS Code", "Add to .vscode/mcp.json in a project (or run \"MCP: Open User Configuration\"):", "servers", bin, true)
	default:
		fmt.Fprintf(c.err, "unknown agent %q; use %s. Any MCP client works with the command: %s mcp\n", agent, strings.Join(setupAgents, ", "), bin)
		return errUsage
	}
	return nil
}

// hook implements agent hooks. It always returns 0 and keeps stdout clean so
// that a problem with memory can never break or pollute an agent session.
func (c *cli) hook(args []string) int {
	if len(args) != 1 || (args[0] != "session-start" && args[0] != "stop") {
		fmt.Fprintln(c.err, "usage: noah hook session-start | stop")
		return 0
	}
	raw, _ := io.ReadAll(io.LimitReader(c.in, 1<<20))
	if args[0] == "stop" {
		return c.hookStop(raw)
	}
	var payload struct {
		Cwd    string `json:"cwd"`
		Source string `json:"source"`
	}
	_ = json.Unmarshal(raw, &payload)
	cwd := payload.Cwd
	if cwd == "" {
		cwd, _ = os.Getwd()
	}
	st, err := openStore()
	if err != nil {
		fmt.Fprintln(c.err, "noah:", err)
		return 0
	}
	defer st.Close()
	space, root := memory.ResolveProject(cwd)
	notice := ""
	if root != "" {
		if r, err := filepath.EvalSymlinks(root); err == nil {
			root = r
		}
		if prev, err := st.NoteRoot(context.Background(), space, root); err == nil {
			notice = hook.RootNotice(space, prev, root)
		}
	}
	// Start-up context is capped (NOAH_START_TOKENS, default 1500): the more a
	// session starts with, the less of the window is left for the work, and the
	// agent can always search for the rest. Pinned notes and decisions come
	// first; recent notes only fill what is left.
	tokens := startTokens()
	ms, err := st.Context(context.Background(), space, 12)
	if err != nil {
		fmt.Fprintln(c.err, "noah:", err)
		return 0
	}
	glob, _ := st.Context(context.Background(), memory.Global, 6)
	budget := memory.CharsForTokens(tokens) * 2 / 3 // StartContext adds half again for global notes
	_ = json.NewEncoder(c.out).Encode(map[string]any{"hookSpecificOutput": map[string]any{
		"hookEventName":     "SessionStart",
		"additionalContext": withNotice(notice, hook.StartContext(payload.Source, space, ms, glob, budget)),
	}})
	// They were offered to the agent, so they count as used (an upper bound:
	// the last few may not have fit the budget).
	ids := make([]int64, 0, len(ms)+len(glob))
	for _, m := range append(append([]memory.Memory{}, ms...), glob...) {
		ids = append(ids, m.ID)
	}
	_ = st.Touch(context.Background(), ids...)
	return 0
}

func withNotice(notice, ctx string) string {
	if notice == "" {
		return ctx
	}
	return notice + "\n\n" + ctx
}

// hookStop asks the agent, once per session and only after substantial work
// with nothing saved to noah, to save what it learned before it stops.
func (c *cli) hookStop(raw []byte) int {
	var in hook.StopInput
	if json.Unmarshal(raw, &in) != nil {
		return 0
	}
	dbPath, err := store.DefaultPath()
	if err != nil {
		return 0
	}
	min := hook.DefaultMinTools
	if v, err := strconv.Atoi(os.Getenv("NOAH_STOP_MIN_TOOLS")); err == nil && v > 0 {
		min = v
	}
	reason := hook.StopReason(in, filepath.Join(filepath.Dir(dbPath), "hooks"), min, time.Now())
	if reason == "" {
		return 0
	}
	_ = json.NewEncoder(c.out).Encode(map[string]any{"decision": "block", "reason": reason})
	return 0
}

// startTokens is the token budget of the SessionStart context.
func startTokens() int {
	if v, err := strconv.Atoi(os.Getenv("NOAH_START_TOKENS")); err == nil && v >= 200 {
		return v
	}
	return 1500
}
