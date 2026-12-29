package capturedwalk

import "testing"

func TestF(t *testing.T) {
	if got := F(); got != 5 {
		t.Fatal("got", got, "want 5")
	}
}
