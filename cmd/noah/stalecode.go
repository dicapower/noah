package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/dicapower/noah/internal/coderefs"
	"github.com/dicapower/noah/internal/memory"
	"github.com/dicapower/noah/internal/store"
)

// staleCode reports the notes that cite project files which are gone, moved
// or changed since the note was saved. It only reads names and modification
// times, changes nothing, and is never run by a hook or an MCP tool: it walks
// the disk, and a session must not wait for that.
func (c *cli) staleCode(ctx context.Context, st *store.Store, space, rootFlag string, limit int, showChanged bool) error {
	type target struct{ space, root string }
	var targets []target
	if rootFlag != "" {
		abs, err := filepath.Abs(rootFlag)
		if err != nil {
			return err
		}
		if space == "" {
			if space, err = currentSpace(""); err != nil {
				return err
			}
		}
		targets = append(targets, target{space, abs})
	} else {
		roots, err := st.SpaceRoots(ctx)
		if err != nil {
			return err
		}
		for _, r := range roots {
			if space == "" || r.Space == space {
				targets = append(targets, target{r.Space, r.Root})
			}
		}
	}

	var sum struct{ spaces, notes, citing, missing, moved, newer, gone int }
	for _, t := range targets {
		fi, err := os.Stat(t.root)
		if err != nil || !fi.IsDir() {
			sum.gone++
			fmt.Fprintf(c.out, "%s: folder not found, skipped (%s)\n", t.space, memory.Sanitize(t.root, 100))
			continue
		}
		sum.spaces++
		var ix *coderefs.Index // built only if something is missing
		var lines []string
		err = st.Each(ctx, t.space, func(m memory.Memory) error {
			sum.notes++
			refs := coderefs.Refs(m.Title + "\n" + m.Content)
			if len(refs) == 0 {
				return nil
			}
			sum.citing++
			since := time.UnixMilli(m.UpdatedAt)
			fs := coderefs.Check(t.root, refs, since, nil)
			for i, f := range fs {
				if f.Status == coderefs.Missing {
					if ix == nil {
						ix = coderefs.BuildIndex(t.root)
					}
					fs[i] = coderefs.Check(t.root, []string{f.Path}, since, ix)[0]
				}
			}
			hit := map[coderefs.Status]bool{}
			for _, f := range fs {
				switch f.Status {
				case coderefs.Missing:
					hit[f.Status] = true
					note := "not found anywhere in the folder"
					if f.Partial {
						note = "not found (the folder is too big to search fully)"
					}
					lines = append(lines, fmt.Sprintf("  #%-5d %-34s %s", m.ID, f.Path, note))
				case coderefs.Moved:
					hit[f.Status] = true
					lines = append(lines, fmt.Sprintf("  #%-5d %-34s file with that name is now at %s", m.ID, f.Path, f.FoundAt))
				case coderefs.Newer:
					if !showChanged {
						continue
					}
					hit[f.Status] = true
					lines = append(lines, fmt.Sprintf("  #%-5d %-34s changed %s, after the note (%s)", m.ID, f.Path,
						f.Modified.UTC().Format("2006-01-02"), since.UTC().Format("2006-01-02")))
				}
			}
			if hit[coderefs.Missing] {
				sum.missing++
			}
			if hit[coderefs.Moved] {
				sum.moved++
			}
			if hit[coderefs.Newer] {
				sum.newer++
			}
			return nil
		})
		if err != nil {
			return err
		}
		if len(lines) == 0 {
			continue
		}
		fmt.Fprintf(c.out, "%s (%s):\n", t.space, memory.Sanitize(t.root, 100))
		for i, l := range lines {
			if i == limit {
				fmt.Fprintf(c.out, "  … and %d more\n", len(lines)-limit)
				break
			}
			fmt.Fprintln(c.out, memory.Sanitize(l, 200))
		}
	}

	if showChanged {
		fmt.Fprintf(c.out, "\nChecked %d notes in %d spaces. %d cite project files; of those, %d cite a missing file, %d a moved one, %d one modified after the note.\n",
			sum.notes, sum.spaces, sum.citing, sum.missing, sum.moved, sum.newer)
	} else {
		fmt.Fprintf(c.out, "\nChecked %d notes in %d spaces. %d cite project files; of those, %d cite a missing file, %d a moved one.\n",
			sum.notes, sum.spaces, sum.citing, sum.missing, sum.moved)
	}
	if sum.gone > 0 {
		fmt.Fprintf(c.out, "%d recorded folders no longer exist.\n", sum.gone)
	}
	if rootFlag == "" {
		all, err := st.Spaces(ctx)
		if err == nil && len(all) > len(targets) {
			fmt.Fprintf(c.out, "%d of %d spaces have no recorded folder yet (a folder is recorded the first time you open that project in Claude Code). Check one now with: noah stale --code --space <name> --root <folder>\n",
				len(all)-len(targets), len(all))
		}
	}
	if showChanged {
		fmt.Fprintln(c.out, "Only the file names and their modification times were read. \"Modified after the note\" is a hint: a fresh clone, a git pull or a branch switch changes file times too.")
	} else {
		fmt.Fprintln(c.out, "Only the file names were read. Add --changed to also list files modified later than the note (noisy after a git pull or branch switch).")
	}
	return nil
}
