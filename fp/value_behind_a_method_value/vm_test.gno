package vbamv168

import "testing"

func TestValueBehindAMethodValue(t *testing.T) {
	if got := R(); got != 5 {
		t.Fatal("got", got, "want", 5)
	}
}
