package mcrc189

import "testing"

func TestMapCountRunsItsCallOnce(t *testing.T) {
	if got := F1(); got != 2 {
		t.Fatal("got", got, "want", 2)
	}
}
