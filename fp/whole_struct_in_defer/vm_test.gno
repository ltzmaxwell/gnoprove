package wsid

import "testing"

func TestPointerKeepsOld(t *testing.T) {
	if got := F(); got != 1 {
		t.Fatal("got", got, "want 1")
	}
}
