// Package coderefs finds the project files a note cites and checks whether
// they are still where the note says. It only reads names and modification
// times under one folder; it never opens a file's content, never runs git and
// never touches the network.
package coderefs

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// maxRefsPerNote keeps one note that pastes a long file listing from
// dominating a report.
const maxRefsPerNote = 20

// maxIndexed bounds the one directory walk used to tell "moved" from
// "missing"; past it the answer is reported as incomplete, not guessed.
const maxIndexed = 150000

// Extensions that make a slash-separated token a file name rather than
// something like "and/or" or "TCP/IP".
var codeExt = map[string]bool{}

func init() {
	for _, e := range strings.Fields(`go mod sum ts tsx js jsx mjs cjs py rb rs java kt kts swift dart c h cc cpp hpp cs php
		sh bash zsh sql json yaml yml toml ini cfg conf md mdx txt html css scss vue svelte lock gradle xml proto tf prisma graphql gql`) {
		codeExt[e] = true
	}
}

// A path starts after a character that cannot be part of one, so "https://x.com/a.go"
// (its slash is preceded by a path character) is not read as a project file.
var pathRe = regexp.MustCompile(`(?:^|[^A-Za-z0-9_./~@+-])((?:\.{1,2}/|/|\.)?[A-Za-z0-9_@+-][A-Za-z0-9_@+.-]*(?:/[A-Za-z0-9_@+.-]+)+\.[A-Za-z][A-Za-z0-9]{0,7})`)

// Refs returns the file paths cited in text, in order of appearance, without
// repeats. A path needs a folder part and a known code, config or document
// extension. Web addresses and anything leaving its folder ("..") are skipped.
func Refs(text string) []string {
	var out []string
	seen := map[string]bool{}
	for _, m := range pathRe.FindAllStringSubmatch(text, -1) {
		p := m[1]
		if !plausible(p) || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
		if len(out) == maxRefsPerNote {
			break
		}
	}
	return out
}

func plausible(p string) bool {
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(p), "."))
	if !codeExt[ext] {
		return false
	}
	segs := strings.Split(strings.TrimPrefix(p, "/"), "/")
	for i, s := range segs {
		// ".." climbs out of the folder; "..." or longer is an elided path ("lib/.../x.dart")
		if len(s) >= 2 && strings.Trim(s, ".") == "" {
			return false
		}
		// dependency folders are not the project's own files, and the index skips them
		if s == "node_modules" || s == "vendor" {
			return false
		}
		// "github.com/x/y.go": a first folder that looks like a domain is a host
		if i == 0 && !strings.HasPrefix(s, ".") && isHost(s) {
			return false
		}
	}
	return true
}

// isHost reports whether a folder name looks like a domain name.
func isHost(s string) bool {
	i := strings.LastIndex(s, ".")
	if i <= 0 {
		return false
	}
	switch strings.ToLower(s[i+1:]) {
	case "com", "org", "net", "io", "dev", "app", "ai", "co", "es", "eu", "edu", "gov":
		return true
	}
	return false
}

// Status says what became of a cited file.
type Status int

const (
	// OK: the file is at the cited path and has not changed since the note.
	OK Status = iota
	// Missing: no file with that path exists anywhere under the folder.
	Missing
	// Moved: nothing at that path, but exactly one file with that name exists elsewhere.
	Moved
	// Newer: the file is there but was modified more than a day after the note
	// was saved (edits on the same day are the session that wrote the note).
	// File modification times also change on a fresh clone or a branch
	// switch, so this is a hint, not proof.
	Newer
)

// Finding is the result for one cited path.
type Finding struct {
	Path     string
	Status   Status
	FoundAt  string    // Moved: where the file with that name lives
	Modified time.Time // Newer: when the file last changed
	// Partial is true when the folder was too large to search completely, so
	// Missing may really be Moved.
	Partial bool
}

// Index is the list of files under a folder, built once and shared by every
// note of that project.
type Index struct {
	files   []string // slash-separated, relative to the folder
	partial bool
}

var skipDirs = map[string]bool{
	".git": true, "node_modules": true, "vendor": true, "dist": true, "build": true, "target": true,
	".next": true, ".nuxt": true, ".venv": true, "venv": true, "__pycache__": true, ".dart_tool": true,
	"Pods": true, ".gradle": true, ".idea": true, ".cache": true,
}

// BuildIndex lists the files under root, skipping dependency and build folders.
func BuildIndex(root string) *Index {
	ix := &Index{}
	filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if p != root && skipDirs[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if len(ix.files) >= maxIndexed {
			ix.partial = true
			return filepath.SkipAll
		}
		if rel, err := filepath.Rel(root, p); err == nil {
			ix.files = append(ix.files, filepath.ToSlash(rel))
		}
		return nil
	})
	sort.Strings(ix.files)
	return ix
}

// under finds a file whose path ends with rel: a note that cites
// "auth/provider.ts" for "src/auth/provider.ts" cites it relative to a
// subfolder, and the file is not lost.
func (ix *Index) under(rel string) string {
	if ix == nil {
		return ""
	}
	suffix := "/" + strings.TrimPrefix(rel, "./")
	for _, f := range ix.files {
		if strings.HasSuffix("/"+f, suffix) {
			return f
		}
	}
	return ""
}

// renamed finds the one file called like rel's last part. Two or more files
// with that name make the guess unsafe, so it answers nothing.
func (ix *Index) renamed(rel string) string {
	if ix == nil {
		return ""
	}
	base, found, n := path.Base(rel), "", 0
	for _, f := range ix.files {
		if path.Base(f) == base {
			found = f
			if n++; n > 1 {
				return ""
			}
		}
	}
	return found
}

// Check looks up each cited path under root. since is when the note was last
// saved. ix may be nil, in which case Moved is never reported. Paths that do
// not belong to root (absolute paths elsewhere) are skipped.
func Check(root string, refs []string, since time.Time, ix *Index) []Finding {
	var out []Finding
	for _, ref := range refs {
		rel := ref
		if filepath.IsAbs(filepath.FromSlash(ref)) {
			r, err := filepath.Rel(root, filepath.FromSlash(ref))
			if err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) {
				continue
			}
			rel = filepath.ToSlash(r)
		}
		rel = strings.TrimPrefix(rel, "./")
		fi, err := os.Lstat(filepath.Join(root, filepath.FromSlash(rel)))
		if os.IsNotExist(err) {
			if at := ix.under(rel); at != "" {
				fi, err = os.Lstat(filepath.Join(root, filepath.FromSlash(at)))
			}
		}
		switch {
		case err == nil:
			f := Finding{Path: rel, Status: OK}
			if fi.ModTime().After(since.Add(24 * time.Hour)) {
				f.Status, f.Modified = Newer, fi.ModTime()
			}
			out = append(out, f)
		case os.IsNotExist(err):
			f := Finding{Path: rel, Status: Missing}
			if at := ix.renamed(rel); at != "" {
				f.Status, f.FoundAt = Moved, at
			} else if ix != nil && ix.partial {
				f.Partial = true
			}
			out = append(out, f)
		}
	}
	return out
}
