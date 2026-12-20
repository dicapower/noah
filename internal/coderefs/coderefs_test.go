package coderefs

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestRefsFindsProjectFiles(t *testing.T) {
	text := "Auth lives in `src/auth/provider.ts` and ./cmd/noah/main.go:42; see also docs/ARCHITECTURE.md, " +
		"src/auth/provider.ts again, and /home/me/app/internal/store/read.go."
	want := []string{"src/auth/provider.ts", "./cmd/noah/main.go", "docs/ARCHITECTURE.md", "/home/me/app/internal/store/read.go"}
	if got := Refs(text); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestRefsIgnoresWhatIsNotAProjectFile(t *testing.T) {
	for _, text := range []string{
		"see https://github.com/dicapower/noah/blob/main/cmd/main.go for it",
		"use and/or. TCP/IP.Yes is not a path",
		"version v1.2/3.4.5 shipped",
		"github.com/x/y.go imports it",
		"example.com/docs/page.md",
		"never read ../../etc/secrets.conf or src/../../x.go",
		"a/b/c without an extension",
		"data/file.unknownext",
	} {
		if got := Refs(text); len(got) != 0 {
			t.Errorf("%q: %v", text, got)
		}
	}
}

func TestRefsCapsOneNote(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 50; i++ {
		b.WriteString("pkg/f")
		b.WriteString(strings.Repeat("x", i+1))
		b.WriteString(".go ")
	}
	if got := Refs(b.String()); len(got) != maxRefsPerNote {
		t.Fatalf("got %d refs", len(got))
	}
}

func write(t *testing.T, root, rel string, mod time.Time) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	os.Chtimes(p, mod, mod)
}

func TestCheckClassifiesEachPath(t *testing.T) {
	root := t.TempDir()
	saved := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	write(t, root, "src/ok.go", saved.Add(-time.Hour))
	write(t, root, "src/changed.go", saved.Add(48*time.Hour))
	write(t, root, "src/new/place/moved.go", saved.Add(-time.Hour))
	write(t, root, "node_modules/dep/skipped.go", saved)
	ix := BuildIndex(root)

	got := Check(root, []string{"src/ok.go", "src/changed.go", "src/old/moved.go", "pkg/other.go", "src/gone.go", "dep/skipped.go",
		"/elsewhere/other.go", filepath.ToSlash(filepath.Join(root, "src/ok.go"))}, saved, ix)
	status := map[string]Status{}
	for _, f := range got {
		status[f.Path] = f.Status
	}
	want := map[string]Status{
		"src/ok.go": OK, "src/changed.go": Newer, "src/gone.go": Missing, "dep/skipped.go": Missing,
		"src/old/moved.go": Moved, "pkg/other.go": Missing,
	}
	for p, s := range want {
		if status[p] != s {
			t.Errorf("%s: got %v, want %v", p, status[p], s)
		}
	}
	if _, ok := status["/elsewhere/other.go"]; ok {
		t.Error("a path outside the folder must be skipped")
	}
	if len(got) != 7 {
		t.Errorf("expected 7 findings (the outside path is skipped), got %d: %+v", len(got), got)
	}
	// the only file with that name elsewhere: moved, with its new place
	if f := Check(root, []string{"src/old/moved.go"}, saved, ix)[0]; f.Status != Moved || f.FoundAt != "src/new/place/moved.go" {
		t.Errorf("moved: %+v", f)
	}
	// cited relative to a subfolder: the file is there, so nothing is wrong
	if f := Check(root, []string{"place/moved.go"}, saved, ix)[0]; f.Status != OK {
		t.Errorf("relative to a subfolder: %+v", f)
	}
	// two files with the same name make a guess unsafe
	write(t, root, "a/twin.go", saved)
	write(t, root, "b/twin.go", saved)
	if f := Check(root, []string{"c/twin.go"}, saved, BuildIndex(root))[0]; f.Status != Missing {
		t.Errorf("ambiguous name: %+v", f)
	}
	// without an index nothing is called moved
	if f := Check(root, []string{"src/old/moved.go"}, saved, nil)[0]; f.Status != Missing {
		t.Errorf("no index: %+v", f)
	}
}

func TestCheckNeverLeavesTheFolder(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	os.WriteFile(filepath.Join(outside, "secret.go"), []byte("x"), 0o644)
	// refs are filtered for ".." by Refs, and Check must not follow an absolute path elsewhere either
	if got := Check(root, []string{filepath.ToSlash(filepath.Join(outside, "secret.go"))}, time.Now(), nil); len(got) != 0 {
		t.Fatalf("outside path was checked: %+v", got)
	}
}

func TestPartialIndexIsReported(t *testing.T) {
	root := t.TempDir()
	write(t, root, "a/b.go", time.Now())
	ix := BuildIndex(root)
	ix.partial = true
	if f := Check(root, []string{"zzz/missing.go"}, time.Now(), ix)[0]; f.Status != Missing || !f.Partial {
		t.Fatalf("%+v", f)
	}
}

func TestRefsSkipsDependencyFoldersAndKeepsDotFolders(t *testing.T) {
	got := Refs("see node_modules/mongodb/lib/a.js, vendor/x/y.go and .husky/init.sh and src/app.ts")
	want := map[string]bool{".husky/init.sh": true, "src/app.ts": true}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for _, g := range got {
		if !want[g] {
			t.Errorf("unexpected %q in %v", g, got)
		}
	}
}

func TestSameDayEditsAreNotNewer(t *testing.T) {
	root := t.TempDir()
	saved := time.Now().Add(-72 * time.Hour)
	write(t, root, "src/same.go", saved.Add(3*time.Hour))
	write(t, root, "src/later.go", saved.Add(30*time.Hour))
	got := Check(root, []string{"src/same.go", "src/later.go"}, saved, nil)
	if got[0].Status != OK || got[1].Status != Newer {
		t.Fatalf("got %+v", got)
	}
}

func TestRefsIgnoresElidedPaths(t *testing.T) {
	if got := Refs("see lib/features/business/.../subscription_actions.dart"); len(got) != 0 {
		t.Fatalf("an elided path is not a file: %v", got)
	}
}
