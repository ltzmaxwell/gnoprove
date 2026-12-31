package oinb173

import (
	"testing"
)

// The gno it was found on answered 1.
func TestOkInANamedBool(t *testing.T) {
	if got := F()*10 + Kind(); got != 72 {
		t.Fatal("got", got, "want", 72)
	}
}
