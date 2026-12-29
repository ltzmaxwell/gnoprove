package mcam190

import "testing"

func TestMapCountAfterTheMapMoves(t *testing.T) {
	if got := F1(); got != 52 {
		t.Fatal("got", got, "want", 52)
	}
}
