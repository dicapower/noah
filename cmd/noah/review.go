package main

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/dicapower/noah/internal/memory"
)

// review lists the notes an agent wrote that the next session start would put
// in the agent's context on its own, so the person can read what the agent
// will be told without being asked. -approve marks notes as read and accepted
// (trust "user"); forgetting or editing them uses the usual commands. Nothing
// here runs automatically: approval is only ever a CLI action.
func (c *cli) review(args []string) error {
	fs := c.flags("review")
	space := fs.String("space", "", "project space (default: from the current folder)")
	approve := fs.Bool("approve", false, "mark the given ids as approved (trust \"user\") instead of listing")
	all := fs.Bool("all", false, "list every agent note of the space that is injected or could be, not only what fits the start-up budget")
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

	sp, err := currentSpace(*space)
	if err != nil {
		return err
	}
	ms, err := st.Context(ctx, sp, 200)
	if err != nil {
		return err
	}
	n := len(ms)
	if !*all {
		// the same budget the session-start hook uses for the project part
		_, n = memory.RenderContextN(sp, ms, memory.CharsForTokens(startTokens())*7/10)
	}
	shown, approved := 0, 0
	for _, m := range ms[:n] {
		if m.Trust == memory.TrustUser {
			approved++
			continue
		}
		shown++
		mark := ""
		if len(m.Flags) > 0 {
			mark = " ⚠"
		}
		fmt.Fprintf(c.out, "#%-5d %-12s %s%s\n", m.ID, m.Kind, memory.Sanitize(m.Title, 90), mark)
	}
	if shown == 0 {
		fmt.Fprintf(c.out, "%s: nothing to review. %d of the notes it would inject are already approved.\n", sp, approved)
		return nil
	}
	fmt.Fprintf(c.out, "\n%s: %d agent notes would be injected at the next session start without being asked (%d already approved).\n", sp, shown, approved)
	fmt.Fprintln(c.out, "Read one with `noah get <id>`. Approve with `noah review -approve <id> ...`; remove with `noah forget <id>`.")
	fmt.Fprintln(c.out, "An approved note can no longer be overwritten by an agent. ⚠ marks a note the detector flagged: read it before approving.")
	return nil
}
