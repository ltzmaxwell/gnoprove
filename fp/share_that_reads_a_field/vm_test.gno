package stra177

import (
	"testing"
)

func TestShareThatReadsAField(t *testing.T) {
	if got := F(func(t *T) { t.K = 1 }); got != 1 {
		t.Fatal("got", got, "want", 1)
	}
}
