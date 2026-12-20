package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/dicapower/noah/internal/memory"
	"github.com/dicapower/noah/internal/store"
)

// review shows the notes an agent wrote that the next session start would put
// in the agent's context on its own, so the person can read what the agent
// will be told without being asked. On a terminal it asks about each note with
// one key (approve, forget, view, skip, quit); with -list or a pipe it only
// lists. -approve marks notes as read and accepted (trust "user"). Nothing
// here runs automatically: approval is only ever a CLI action.
func (c *cli) review(args []string) error {
	fs := c.flags("review")
	space := fs.String("space", "", "project space (default: from the current folder)")
	every := fs.Bool("every", false, "review every space, not only the current project")
	approve := fs.Bool("approve", false, "mark the given ids as approved (trust \"user\") and exit")
	list := fs.Bool("list", false, "only list, never ask")
	ask := fs.Bool("i", false, "ask about each note even when the input is not a terminal")
	all := fs.Bool("all", false, "include every agent note that could be injected, not only what fits the start-up budget")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	st, err := openStore()
	if err != nil {
		return err
	}
	defer st.Close()
	ctx := context.Background()

	if *approve {
		if len(pos) == 0 {
			fmt.Fprintln(c.err, "usage: noah review -approve <id> [<id>...]")
			return errUsage
		}
		for _, p := range pos {
			id, err := strconv.ParseInt(strings.TrimPrefix(p, "#"), 10, 64)
			if err != nil {
				return fmt.Errorf("%q is not a memory id", p)
			}
			m, err := st.Approve(ctx, id)
			if err != nil {
				return fmt.Errorf("#%d: %w", id, err)
			}
			fmt.Fprintf(c.out, "#%d approved (%s, %s)\n", m.ID, m.Space, m.Kind)
		}
		return nil
	}

	var spaces []string
	if *every {
		infos, err := st.Spaces(ctx)
		if err != nil {
			return err
		}
		for _, in := range infos {
			spaces = append(spaces, in.Name)
		}
	} else {
		sp, err := currentSpace(*space)
		if err != nil {
			return err
		}
		spaces = []string{sp}
	}

	var todo []memory.Memory
	approved := 0
	for _, sp := range spaces {
		ms, err := st.Context(ctx, sp, 200)
		if err != nil {
			return err
		}
		n := len(ms)
		if !*all {
			// the same budget the session-start hook uses for the project part
			_, n = memory.RenderContextN(sp, ms, memory.CharsForTokens(startTokens())*7/10)
		}
		for _, m := range ms[:n] {
			if m.Trust == memory.TrustUser {
				approved++
				continue
			}
			todo = append(todo, m)
		}
	}
	if len(todo) == 0 {
		fmt.Fprintf(c.out, "Nothing to review. %d of the notes that would be injected are already approved.\n", approved)
		return nil
	}

	if !*list && (*ask || inputIsTerminal(c.in)) {
		return c.reviewAsk(ctx, st, todo, len(spaces) > 1)
	}
	for _, m := range todo {
		mark := ""
		if len(m.Flags) > 0 {
			mark = " ⚠"
		}
		where := ""
		if len(spaces) > 1 {
			where = m.Space + "  "
		}
		fmt.Fprintf(c.out, "#%-5d %-12s %s%s%s\n", m.ID, m.Kind, where, memory.Sanitize(m.Title, 90), mark)
	}
	fmt.Fprintf(c.out, "\n%d agent notes would be injected at the next session start without being asked (%d already approved).\n", len(todo), approved)
	fmt.Fprintln(c.out, "Run `noah review` in a terminal to go through them one by one, or `noah review -approve <id> ...` to accept some.")
	return nil
}

// reviewAsk goes through the notes one at a time with a single-key answer.
func (c *cli) reviewAsk(ctx context.Context, st *store.Store, todo []memory.Memory, showSpace bool) error {
	in := bufio.NewReader(c.in)
	fmt.Fprintf(c.out, "%d agent notes would be injected at the next session start without being asked.\n", len(todo))
	fmt.Fprintln(c.out, "a = approve (it becomes yours; agents can no longer overwrite it)   f = forget (deleted for good)")
	fmt.Fprintln(c.out, "v = view the whole note   s = skip   q = quit")
	var nA, nF, nS int
	for i, m := range todo {
		mark := ""
		if len(m.Flags) > 0 {
			mark = "  ⚠ flagged by the detector: read it before approving"
		}
		where := ""
		if showSpace {
			where = m.Space + " · "
		}
		fmt.Fprintf(c.out, "\n[%d/%d] #%d  %s%s%s\n", i+1, len(todo), m.ID, where, m.Kind, mark)
		fmt.Fprintf(c.out, "%s\n", memory.Sanitize(m.Title, 120))
		fmt.Fprintf(c.out, "%s\n", preview(m.Content, 280))
	prompt:
		for {
			fmt.Fprint(c.out, "approve / forget / view / skip / quit [a/f/v/s/q]? ")
			line, err := in.ReadString('\n')
			ans := strings.ToLower(strings.TrimSpace(line))
			if err != nil && ans == "" {
				fmt.Fprintln(c.out)
				ans = "q"
			}
			switch ans {
			case "a":
				if _, err := st.Approve(ctx, m.ID); err != nil {
					return err
				}
				nA++
				break prompt
			case "f":
				if err := st.Forget(ctx, "", m.ID); err != nil {
					return err
				}
				nF++
				break prompt
			case "v":
				fmt.Fprintf(c.out, "\n%s\n\n", memory.Sanitize(m.Content, 4000))
			case "s", "":
				nS++
				break prompt
			case "q":
				fmt.Fprintf(c.out, "\nApproved %d, forgot %d, skipped %d, left %d.\n", nA, nF, nS, len(todo)-i)
				return nil
			}
		}
	}
	fmt.Fprintf(c.out, "\nDone. Approved %d, forgot %d, skipped %d.\n", nA, nF, nS)
	return nil
}

// preview is the first characters of a note on one line.
func preview(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if len([]rune(s)) > n {
		s = string([]rune(s)[:n]) + "…"
	}
	return memory.Sanitize(s, n+4)
}

// inputIsTerminal reports whether r is an interactive terminal.
func inputIsTerminal(r io.Reader) bool {
	f, ok := r.(*os.File)
	return ok && isTerminal(f)
}
