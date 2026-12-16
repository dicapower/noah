package store

import (
	"context"
	"testing"

	"github.com/dicapower/noah/internal/memory"
	"github.com/dicapower/noah/internal/secrets"
)

func TestVerifyFindsMatchesAndMisses(t *testing.T) {
	s := open(t, secrets.Redact)
	ctx := context.Background()
	a := save(t, s, memory.Input{Space: "p", Title: "Retry", Content: "Payments retry 3 times", Topic: "pay/retry"})
	receipt := memory.Fingerprint(a.Memory.Content)

	r, err := s.Verify(ctx, a.Memory.ID, receipt)
	if err != nil || !r.Found || !r.Match || r.Fingerprint != receipt {
		t.Fatalf("stored note must verify: %+v %v", r, err)
	}
	if r, _ = s.Verify(ctx, a.Memory.ID, ""); !r.Found || !r.Match {
		t.Fatalf("no receipt only checks existence: %+v", r)
	}
	if r, _ = s.Verify(ctx, a.Memory.ID, "ffffffffffff"); !r.Found || r.Match {
		t.Fatalf("a wrong receipt must not match: %+v", r)
	}
	if r, _ = s.Verify(ctx, 999, receipt); r.Found || r.Match {
		t.Fatalf("a missing note must not verify: %+v", r)
	}

	// A revision changes the content, so the old receipt stops matching and the
	// new one does.
	b := save(t, s, memory.Input{Space: "p", Content: "Payments retry 5 times", Topic: "pay/retry"})
	if r, _ = s.Verify(ctx, a.Memory.ID, receipt); r.Match {
		t.Fatalf("the receipt of a replaced revision must not match: %+v", r)
	}
	if r, _ = s.Verify(ctx, b.Memory.ID, memory.Fingerprint(b.Memory.Content)); !r.Match {
		t.Fatalf("the receipt of the latest save must match: %+v", r)
	}
}

func TestFingerprintFollowsStoredContent(t *testing.T) {
	// The receipt is computed on what was stored, after redaction, so verify
	// agrees with the database even when the caller's text was changed on the way in.
	s := open(t, secrets.Redact)
	r := save(t, s, memory.Input{Space: "p", Content: "deploy key is AKIAIOSFODNN7EXAMPLE for staging"})
	if r.Redactions == 0 {
		t.Skip("secret scanner did not flag the sample key")
	}
	v, _ := s.Verify(context.Background(), r.Memory.ID, memory.Fingerprint(r.Memory.Content))
	if !v.Match {
		t.Fatalf("receipt of redacted content must verify: %+v", v)
	}
	if memory.Fingerprint("deploy key is AKIAIOSFODNN7EXAMPLE for staging") == memory.Fingerprint(r.Memory.Content) {
		t.Fatal("the original text should not be the fingerprinted one")
	}
}
