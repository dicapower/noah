package store

import (
	"context"
	"github.com/dicapower/noah/internal/secrets"
	"testing"
)

func TestNoteRootReportsADifferentFolder(t *testing.T) {
	s := open(t, secrets.Redact)
	ctx := context.Background()
	steps := []struct{ space, root, want string }{
		{"app", "/work/app", ""},          // first sight
		{"app", "/work/app", ""},          // same folder again
		{"app", "/play/app", "/work/app"}, // another project with the same name
		{"app", "/play/app", ""},          // the record follows the latest folder
		{"app", "/work/app", "/play/app"}, // switching back is reported again
		{"other", "/x/other", ""},         // spaces are independent
		{"", "/x", ""},                    // nothing to record
		{"app", "", ""},
	}
	for i, st := range steps {
		got, err := s.NoteRoot(ctx, st.space, st.root)
		if err != nil || got != st.want {
			t.Fatalf("step %d %+v: got %q, %v", i, st, got, err)
		}
	}
}
