package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/dicapower/noah/internal/memory"
)

// VerifyResult is the answer to "is this note really stored?".
type VerifyResult struct {
	ID          int64  `json:"id"`
	Found       bool   `json:"found"`
	Fingerprint string `json:"fingerprint,omitempty"` // of the content as stored now
	Match       bool   `json:"match"`                 // found, and the fingerprint given (if any) agrees
}

// Verify reads the note back from the database, not from memory of the save,
// and compares its fingerprint with the receipt the caller was given. An empty
// receipt only checks that the note exists. A revised note changes its
// fingerprint, so verify the receipt of the latest save.
func (s *Store) Verify(ctx context.Context, id int64, receipt string) (VerifyResult, error) {
	res := VerifyResult{ID: id}
	var content string
	err := s.r.QueryRowContext(ctx, `SELECT content FROM memories WHERE id=?`, id).Scan(&content)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return res, nil
	case err != nil:
		return res, err
	}
	res.Found = true
	res.Fingerprint = memory.Fingerprint(content)
	receipt = strings.ToLower(strings.TrimSpace(receipt))
	res.Match = receipt == "" || strings.HasPrefix(res.Fingerprint, receipt)
	return res, nil
}
