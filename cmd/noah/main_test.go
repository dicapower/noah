package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type result struct {
	code     int
	out, err string
}

func runCLI(t *testing.T, stdin string, args ...string) result {
	t.Helper()
	var o, e bytes.Buffer
	code := run(args, strings.NewReader(stdin), &o, &e)
	return result{code, o.String(), e.String()}
}

func env(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	proj := filepath.Join(dir, "my-proj")
	os.MkdirAll(filepath.Join(proj, ".git"), 0o755)
	home := filepath.Join(dir, "home")
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("NOAH_DB", filepath.Join(dir, "db", "noah.db"))
	t.Setenv("NOAH_SPACE", "")
	t.Setenv("NOAH_SECRETS", "")
	wd, _ := os.Getwd()
	t.Cleanup(func() { os.Chdir(wd) })
	if err := os.Chdir(proj); err != nil {
		t.Fatal(err)
	}
	return proj
}

func TestSaveSearchForgetFlow(t *testing.T) {
	env(t)
	r := runCLI(t, "", "save", "--kind", "decision", "--topic", "db/choice", "We chose SQLite for local storage")
	if r.code != 0 || !strings.Contains(r.out, "saved #1 in my-proj") {
		t.Fatalf("save: %+v", r)
	}
	r = runCLI(t, "", "save", "--topic", "db/choice", "We chose SQLite with WAL for local storage")
	if r.code != 0 || !strings.Contains(r.out, "updated (revision 2)") {
		t.Fatalf("update: %+v", r)
	}
	r = runCLI(t, "", "search", "what did we choose for local storage?")
	if r.code != 0 || !strings.Contains(r.out, "#1 [decision · user") {
		t.Fatalf("search: %+v", r)
	}
	r = runCLI(t, "", "search", "--json", "storage")
	if r.code != 0 || !strings.HasPrefix(r.out, "[") {
		t.Fatalf("json search: %+v", r)
	}
	r = runCLI(t, "", "get", "#1")
	if !strings.Contains(r.out, "with WAL") || !strings.Contains(r.out, "revision 2") {
		t.Fatalf("get: %+v", r)
	}
	if r = runCLI(t, "", "forget", "1"); r.code != 0 {
		t.Fatalf("forget: %+v", r)
	}
	if r = runCLI(t, "", "get", "1"); r.code != 1 || !strings.Contains(r.err, "not found") {
		t.Fatalf("get after forget: %+v", r)
	}
}

func TestSaveFromStdinAndSecretWarning(t *testing.T) {
	env(t)
	key := "AKIA" + "ABCDEFGHIJKLMNOP"
	r := runCLI(t, "key is "+key+"\nmore", "save", "-")
	if r.code != 0 || !strings.Contains(r.err, "redacted") || strings.Contains(r.out, key) {
		t.Fatalf("stdin save: %+v", r)
	}
	t.Setenv("NOAH_SECRETS", "block")
	r = runCLI(t, "key is "+key, "save", "-")
	if r.code != 1 || !strings.Contains(r.err, "secret") {
		t.Fatalf("block policy: %+v", r)
	}
}

func TestDoctorAndSpaces(t *testing.T) {
	env(t)
	runCLI(t, "", "save", "something worth keeping")
	r := runCLI(t, "", "doctor")
	if r.code != 0 || !strings.Contains(r.out, "[ok  ] search index matches the data") {
		t.Fatalf("doctor: %+v", r)
	}
	r = runCLI(t, "", "spaces")
	if !strings.Contains(r.out, "* my-proj") {
		t.Fatalf("spaces: %+v", r)
	}
	if r = runCLI(t, "", "space"); strings.TrimSpace(r.out) != "my-proj" {
		t.Fatalf("space: %+v", r)
	}
}

func TestHookSessionStartIsQuietAndValid(t *testing.T) {
	proj := env(t)
	r0 := runCLI(t, cwdJSON(proj, ""), "hook", "session-start")
	if r0.code != 0 || !strings.Contains(r0.out, "mem_save") || strings.Contains(r0.out, "<noah-memory") {
		t.Fatalf("empty store must still print the protocol, without a memory block: %+v", r0)
	}
	if r := runCLI(t, cwdJSON(proj, "compact"), "hook", "session-start"); !strings.Contains(r.out, "compacted") {
		t.Fatalf("compact source must say so: %+v", r)
	}
	runCLI(t, "", "save", "Remember the deploy checklist")
	r := runCLI(t, cwdJSON(proj, ""), "hook", "session-start")
	if r.code != 0 || !strings.Contains(r.out, `"hookEventName":"SessionStart"`) || !strings.Contains(r.out, "deploy checklist") {
		t.Fatalf("hook output: %+v", r)
	}
	// a broken database must not fail the agent session
	blocker := filepath.Join(t.TempDir(), "a-file")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("NOAH_DB", filepath.Join(blocker, "noah.db")) // parent is a file: cannot be created, on any OS
	if r := runCLI(t, `{}`, "hook", "session-start"); r.code != 0 || r.out != "" {
		t.Fatalf("hook must swallow errors: %+v", r)
	}
}

func TestUsageAndUnknown(t *testing.T) {
	env(t)
	if r := runCLI(t, ""); r.code != 2 {
		t.Fatalf("no args => 2, got %+v", r)
	}
	if r := runCLI(t, "", "nope"); r.code != 2 || !strings.Contains(r.err, "unknown command") {
		t.Fatalf("unknown: %+v", r)
	}
	if r := runCLI(t, "", "version"); r.code != 0 || !strings.HasPrefix(r.out, "noah ") {
		t.Fatalf("version: %+v", r)
	}
	if r := runCLI(t, "", "setup", "cursor"); r.code != 0 || !strings.Contains(r.out, `"mcpServers"`) {
		t.Fatalf("setup cursor: %+v", r)
	}
}

// Every agent gets a config that launches `noah mcp`; JSON ones must parse.
func TestSetupPrintsValidConfigForEachAgent(t *testing.T) {
	for _, a := range []string{"claude-code", "cursor", "codex", "opencode", "gemini", "windsurf", "copilot"} {
		r := runCLI(t, "", "setup", a)
		if r.code != 0 || !strings.Contains(r.out, "mcp") {
			t.Fatalf("setup %s: %+v", a, r)
		}
		if a == "codex" || a == "claude-code" {
			continue
		}
		i := strings.Index(r.out, "{")
		var v map[string]any
		if err := json.Unmarshal([]byte(r.out[i:]), &v); err != nil {
			t.Fatalf("setup %s: invalid JSON: %v\n%s", a, err, r.out)
		}
	}
	if r := runCLI(t, "", "setup", "nope"); r.code != 2 || !strings.Contains(r.err, "codex") {
		t.Fatalf("setup nope: %+v", r)
	}
}

func TestHookStopBlocksOnceThenAllows(t *testing.T) {
	env(t)
	dir := t.TempDir()
	tr := filepath.Join(dir, "t.jsonl")
	var b strings.Builder
	for i := 0; i < 12; i++ {
		b.WriteString(`{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Bash"}]}}` + "\n")
	}
	if err := os.WriteFile(tr, []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	pj, _ := json.Marshal(map[string]string{"session_id": "sess-1", "transcript_path": tr}) // escapes Windows backslashes
	payload := string(pj)
	r := runCLI(t, payload, "hook", "stop")
	if r.code != 0 || !strings.Contains(r.out, `"decision":"block"`) || !strings.Contains(r.out, "mem_save") {
		t.Fatalf("first stop should ask to save: %+v", r)
	}
	if r := runCLI(t, payload, "hook", "stop"); r.code != 0 || r.out != "" {
		t.Fatalf("second stop must stay silent: %+v", r)
	}
	if r := runCLI(t, `not json`, "hook", "stop"); r.code != 0 || r.out != "" {
		t.Fatalf("garbage input must be swallowed: %+v", r)
	}
}

func TestGlobalMemoryAndMove(t *testing.T) {
	proj := env(t)
	_ = proj
	runCLI(t, "", "save", "--space", "global", "--title", "Language", "Always answer in Spanish from Spain")
	if r := runCLI(t, "", "search", "which language do we answer in"); !strings.Contains(r.out, "global") || !strings.Contains(r.out, "Spanish from Spain") {
		t.Fatalf("project search must include global: %+v", r)
	}
	if r := runCLI(t, "", "context"); !strings.Contains(r.out, `space="global"`) {
		t.Fatalf("context must include global: %+v", r)
	}
	runCLI(t, "", "save", "--space", "someproj", "--title", "Hosting", "Everything runs on Dokploy")
	r := runCLI(t, "", "search", "--all", "Dokploy")
	if !strings.Contains(r.out, "someproj") {
		t.Fatalf("setup failed: %+v", r)
	}
	id := strings.TrimPrefix(strings.Fields(strings.SplitN(r.out, "\n", 3)[1])[0], "#")
	if m := runCLI(t, "", "move", id, "global"); m.code != 0 || !strings.Contains(m.out, "now in global") {
		t.Fatalf("move: %+v", m)
	}
	if r := runCLI(t, "", "search", "Dokploy"); !strings.Contains(r.out, "global") {
		t.Fatalf("moved memory must show up as global: %+v", r)
	}
	if m := runCLI(t, "", "move", "x"); m.code != 2 {
		t.Fatalf("bad usage must return 2: %+v", m)
	}
}

// cwdJSON builds a hook payload; json.Marshal escapes the backslashes of Windows paths.
func cwdJSON(cwd, source string) string {
	m := map[string]string{"cwd": cwd}
	if source != "" {
		m["source"] = source
	}
	b, _ := json.Marshal(m)
	return string(b)
}

func TestVerifyReceipt(t *testing.T) {
	env(t)
	r := runCLI(t, "", "save", "We chose SQLite for local storage")
	i := strings.Index(r.out, "(receipt ")
	if r.code != 0 || i < 0 {
		t.Fatalf("save prints no receipt: %+v", r)
	}
	receipt := strings.TrimSuffix(strings.TrimSpace(r.out[i+len("(receipt "):]), ")")
	if len(receipt) != 12 {
		t.Fatalf("receipt %q should be 12 characters", receipt)
	}
	if r = runCLI(t, "", "verify", "1", receipt); r.code != 0 || !strings.Contains(r.out, "ok #1") {
		t.Fatalf("verify with receipt: %+v", r)
	}
	if r = runCLI(t, "", "verify", "1"); r.code != 0 {
		t.Fatalf("verify without receipt only checks existence: %+v", r)
	}
	if r = runCLI(t, "", "verify", "1", "000000000000"); r.code != 1 || !strings.Contains(r.err, "differs") {
		t.Fatalf("a wrong receipt must fail: %+v", r)
	}
	if r = runCLI(t, "", "verify", "99"); r.code != 1 || !strings.Contains(r.err, "not stored") {
		t.Fatalf("a missing note must fail: %+v", r)
	}
	if r = runCLI(t, "", "verify"); r.code != 2 {
		t.Fatalf("verify without id is a usage error: %+v", r)
	}
	// Revising the note changes its content, so the old receipt no longer matches.
	runCLI(t, "", "forget", "1")
	if r = runCLI(t, "", "verify", "1", receipt); r.code != 1 {
		t.Fatalf("a forgotten note must not verify: %+v", r)
	}
}

func TestHookWarnsWhenTwoProjectsShareAFolderName(t *testing.T) {
	env(t)
	base := t.TempDir()
	a := filepath.Join(base, "work", "app")
	b := filepath.Join(base, "play", "app")
	for _, d := range []string{a, b} {
		os.MkdirAll(filepath.Join(d, ".git"), 0o755)
	}
	first := runCLI(t, cwdJSON(a, ""), "hook", "session-start")
	again := runCLI(t, cwdJSON(a, ""), "hook", "session-start")
	if strings.Contains(first.out, "noah notice") || strings.Contains(again.out, "noah notice") {
		t.Fatalf("the same folder must never be reported: %s %s", first.out, again.out)
	}
	other := runCLI(t, cwdJSON(b, ""), "hook", "session-start")
	if other.code != 0 || !strings.Contains(other.out, "noah notice") || !strings.Contains(other.out, `"hookEventName":"SessionStart"`) {
		t.Fatalf("a second project with the same name must be reported in valid hook output: %+v", other)
	}
	// a .noah file gives the second project its own space and ends the warning
	os.WriteFile(filepath.Join(b, ".noah"), []byte("app-play\n"), 0o644)
	if r := runCLI(t, cwdJSON(b, ""), "hook", "session-start"); strings.Contains(r.out, "noah notice") {
		t.Fatalf(".noah must resolve the collision: %s", r.out)
	}
}

func TestStaleCodeReportsMissingMovedAndChangedFiles(t *testing.T) {
	proj := env(t)
	// the hook records the project folder, as it does when you open the project in Claude Code
	runCLI(t, cwdJSON(proj, ""), "hook", "session-start")
	write := func(rel string, mod time.Time) {
		p := filepath.Join(proj, filepath.FromSlash(rel))
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte("x"), 0o644)
		os.Chtimes(p, mod, mod)
	}
	write("src/ok.ts", time.Now().Add(-48*time.Hour))
	write("src/changed.ts", time.Now().Add(48*time.Hour))
	write("lib/moved/here.ts", time.Now().Add(-48*time.Hour))
	runCLI(t, "", "save", "--topic", "a", "Auth is in src/ok.ts")
	runCLI(t, "", "save", "--topic", "b", "Roles live in src/changed.ts")
	runCLI(t, "", "save", "--topic", "c", "Helper was in src/old/here.ts")
	runCLI(t, "", "save", "--topic", "d", "Old entry point src/gone.ts is removed")
	runCLI(t, "", "save", "--topic", "e", "Nothing about files here")

	// by default modified-after-the-note is not listed: it was mostly noise on real notes
	d := runCLI(t, "", "stale", "--code")
	if d.code != 0 || strings.Contains(d.out, "after the note") ||
		!strings.Contains(d.out, "Checked 5 notes in 1 spaces. 4 cite project files; of those, 1 cite a missing file, 1 a moved one.") {
		t.Fatalf("default output must leave out changed files:\n%+v", d)
	}
	r := runCLI(t, "", "stale", "--code", "--changed")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	for _, want := range []string{
		"src/changed.ts", "after the note",
		"src/old/here.ts", "now at lib/moved/here.ts",
		"src/gone.ts", "not found anywhere in the folder",
		"Checked 5 notes in 1 spaces. 4 cite project files; of those, 1 cite a missing file, 1 a moved one, 1 one modified after the note.",
	} {
		if !strings.Contains(r.out, want) {
			t.Errorf("missing %q in:\n%s", want, r.out)
		}
	}
	if strings.Contains(r.out, "src/ok.ts  ") {
		t.Errorf("an unchanged file must not be listed:\n%s", r.out)
	}
	// it only reports: nothing was deleted or edited
	if s := runCLI(t, "", "context"); !strings.Contains(s.out, "src/gone.ts") {
		t.Errorf("stale --code must not change notes:\n%s", s.out)
	}
}

func TestStaleCodeWithRootChecksOneSpaceAndSaysWhatIsMissing(t *testing.T) {
	proj := env(t)
	runCLI(t, "", "save", "Config is in cfg/app.yaml")
	// no hook has run, so no folder is recorded: the plain command says so
	r := runCLI(t, "", "stale", "--code")
	if !strings.Contains(r.out, "Checked 0 notes in 0 spaces") || !strings.Contains(r.out, "have no recorded folder yet") {
		t.Fatalf("%s", r.out)
	}
	r = runCLI(t, "", "stale", "--code", "--root", proj)
	if !strings.Contains(r.out, "cfg/app.yaml") || !strings.Contains(r.out, "1 cite a missing file") {
		t.Fatalf("%s", r.out)
	}
	// a folder that no longer exists is skipped, not an error
	runCLI(t, cwdJSON(proj, ""), "hook", "session-start")
	os.RemoveAll(proj)
	if r := runCLI(t, "", "stale", "--code"); r.code != 0 || !strings.Contains(r.out, "folder not found, skipped") {
		t.Fatalf("%+v", r)
	}
}

func TestReviewListsInjectedAgentNotesAndApproveRaisesTrust(t *testing.T) {
	env(t)
	runCLI(t, "", "save", "--kind", "decision", "--topic", "a", "Use SQLite for storage")
	runCLI(t, "", "save", "--kind", "decision", "--topic", "b", "Deploy from main only")

	// notes saved from the CLI are the user's own: nothing to review
	r := runCLI(t, "", "review")
	if r.code != 0 || !strings.Contains(r.out, "Nothing to review") {
		t.Fatalf("user notes need no review: %+v", r)
	}
	// the CLI writes trust "user"; make them agent notes the way an agent would
	for _, id := range []string{"1", "2"} {
		agentTrust(t, id)
	}
	r = runCLI(t, "", "review")
	if !strings.Contains(r.out, "2 agent notes would be injected") {
		t.Fatalf("agent notes should be counted: %s", r.out)
	}
	if a := runCLI(t, "", "review", "-approve", "1"); a.code != 0 || !strings.Contains(a.out, "#1 approved") {
		t.Fatalf("%+v", a)
	}
	r = runCLI(t, "", "review")
	if strings.Contains(r.out, "Use SQLite") || !strings.Contains(r.out, "1 already approved") {
		t.Fatalf("approved note must leave the list: %s", r.out)
	}
	if bad := runCLI(t, "", "review", "-approve", "999"); bad.code == 0 {
		t.Fatalf("an unknown id must fail: %+v", bad)
	}
}

// agentTrust turns a note the CLI saved (trust "user") into one an agent wrote.
func agentTrust(t *testing.T, id string) {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+os.Getenv("NOAH_DB"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`UPDATE memories SET trust='agent' WHERE id=?`, id); err != nil {
		t.Fatal(err)
	}
}

func TestReviewAsksOneKeyPerNote(t *testing.T) {
	env(t)
	runCLI(t, "", "save", "--kind", "decision", "--topic", "a", "Keep this one")
	runCLI(t, "", "save", "--kind", "decision", "--topic", "b", "Drop this one")
	runCLI(t, "", "save", "--kind", "decision", "--topic", "c", "Leave this one")
	for _, id := range []string{"1", "2", "3"} {
		agentTrust(t, id)
	}
	// newest first: #3 skip, #2 forget, #1 approve
	r := runCLI(t, "s\nf\na\n", "review", "-i")
	if r.code != 0 || !strings.Contains(r.out, "Approved 1, forgot 1, skipped 1") {
		t.Fatalf("%+v", r)
	}
	if g := runCLI(t, "", "get", "2"); g.code == 0 {
		t.Errorf("#2 should be forgotten: %+v", g)
	}
	if l := runCLI(t, "", "review", "-list"); !strings.Contains(l.out, "Leave this one") || strings.Contains(l.out, "Keep this one") {
		t.Errorf("only the skipped note is left to review: %s", l.out)
	}
	// closing the input quits without touching anything
	if q := runCLI(t, "", "review", "-i"); q.code != 0 || !strings.Contains(q.out, "left 1") {
		t.Errorf("%+v", q)
	}
}
