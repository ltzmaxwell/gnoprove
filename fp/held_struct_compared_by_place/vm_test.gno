package hsc

import "testing"

func TestSameIsTrue(t *testing.T) {
	if got := Same(); got != true {
		t.Fatal("got", got, "want true")
	}
}
