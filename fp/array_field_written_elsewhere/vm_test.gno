package afwez

import "testing"

func TestOtherFileWrites(t *testing.T) {
	if got := Look(); got != 1 {
		t.Fatal("got", got, "want", 1)
	}
}
