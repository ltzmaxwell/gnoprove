package vrl

import "testing"

func TestBothIsNine(t *testing.T) {
	if got := Both(); got != 9 {
		t.Fatal("got", got, "want 9")
	}
}
