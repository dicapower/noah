package store

import (
	"context"

	"github.com/dicapower/noah/internal/memory"
)

// Approve marks a memory as read and accepted by the user (trust "user"). Only
// the CLI calls it: an agent can never raise a note's trust, and a note the
// user approved can no longer be overwritten by an agent.
func (s *Store) Approve(ctx context.Context, id int64) (memory.Memory, error) {
	res, err := s.w.ExecContext(ctx, `UPDATE memories SET trust=? WHERE id=?`, string(memory.TrustUser), id)
	if err != nil {
		return memory.Memory{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return memory.Memory{}, ErrNotFound
	}
	return s.Get(ctx, "", id)
}
