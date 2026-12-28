package asglocal

import "testing"

func TestStoreIsFive(t *testing.T) {
	if got := Store(); got != 5 {
		t.Fatal("got", got, "want 5")
	}
}
