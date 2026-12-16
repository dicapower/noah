package store

import (
	"context"
	"database/sql"
	"errors"
	"runtime"
	"strings"
)

// sameFolder compares two folder paths. macOS and Windows file systems ignore
// case by default, and the agent may report the same folder spelled both ways.
func sameFolder(a, b string) bool {
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// NoteRoot records the folder a space is being used from and returns the
// folder it was last used from when that is a different one ("" otherwise).
// A difference means either a project moved or two projects share a folder
// name and therefore a space. The record always ends up pointing at root, so a
// moved project is reported once, while two projects used in turn are reported
// each time the agent switches between them.
func (s *Store) NoteRoot(ctx context.Context, space, root string) (previous string, err error) {
	if space == "" || root == "" {
		return "", nil
	}
	tx, err := s.w.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	now := s.now().UnixMilli()
	var old string
	switch err := tx.QueryRowContext(ctx, `SELECT root FROM space_roots WHERE space=?`, space).Scan(&old); {
	case errors.Is(err, sql.ErrNoRows):
		if _, err := tx.ExecContext(ctx, `INSERT INTO space_roots(space, root, seen_at) VALUES (?,?,?)`, space, root, now); err != nil {
			return "", err
		}
	case err != nil:
		return "", err
	case !sameFolder(old, root):
		if _, err := tx.ExecContext(ctx, `UPDATE space_roots SET root=?, seen_at=? WHERE space=?`, root, now, space); err != nil {
			return "", err
		}
		previous = old
	}
	return previous, tx.Commit()
}
