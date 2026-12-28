package rohf

import "testing"

func TestPointerKeepsOld(t *testing.T) {
	if got := F().X; got != 5 {
		t.Fatal("got", got, "want 5")
	}
}
