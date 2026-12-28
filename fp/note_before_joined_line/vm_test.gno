package nbjlz

import "testing"

func TestBoth(t *testing.T) {
	if n, ok := F(); n != 50 || !ok {
		t.Fatal("got", n, ok, "want 50 true")
	}
}
