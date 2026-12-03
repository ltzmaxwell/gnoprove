package demo

import "testing"

func TestNaNKeyMisses(t *testing.T) {
	if Get() {
		t.Fatal("Get returned true; a NaN-holding key never matches")
	}
}
