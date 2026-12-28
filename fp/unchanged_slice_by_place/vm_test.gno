package usbp

import "testing"

func TestChanges(t *testing.T) {
	s := []int{0}
	F(s)
	if s[0] != 7 {
		t.Fatal("got", s[0], "want 7")
	}
}
