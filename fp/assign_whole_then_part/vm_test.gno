package wtp

import "testing"

func TestFirstIsEight(t *testing.T) {
	if got := First(); got != 8 {
		t.Fatal("got", got, "want 8")
	}
}
