package asr

import "testing"

func TestStoreIsThree(t *testing.T) {
	if got := Store(); got != 3 {
		t.Fatal("got", got, "want 3")
	}
}
