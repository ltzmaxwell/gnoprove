package claims

// Hand-written VM evidence for the claims on the page: A starts at 0 and A's
// box starts at Note 1. A crossing call needs a realm, so the "after B's
// call" side is the two filetests, not this test. A test is not the proof.

import (
	"testing"

	a "gno.land/r/gnoprove/golden/crossrealm"
)

func TestCountStartsAtZero(t *testing.T) {
	if got := a.Count(); got != 0 {
		t.Fatalf("Count() = %d, want 0", got)
	}
}

func TestBoxNoteStartsAtOne(t *testing.T) {
	if got := a.Box().Note; got != 1 {
		t.Fatalf("Box().Note = %d, want 1", got)
	}
}
