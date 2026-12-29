package mrbk190

import "testing"

func TestMapReadBeforeTheKeyRuns(t *testing.T) {
	if got := F1(); got != 1 {
		t.Fatal("got", got, "want", 1)
	}
}
