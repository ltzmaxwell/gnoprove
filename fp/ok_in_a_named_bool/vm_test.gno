package oinb173

import (
	"testing"
)

func TestOkInANamedBool(t *testing.T) {
	if got := F()*10 + Kind(); got != 1 {
		t.Fatal("got", got, "want", 1)
	}
}
