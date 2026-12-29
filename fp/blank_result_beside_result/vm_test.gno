package brbr142

import "testing"

func TestBlankResultBesideResult(t *testing.T) {
	if got := F(5); got != 7 {
		t.Fatal("got", got, "want", 7)
	}
}
