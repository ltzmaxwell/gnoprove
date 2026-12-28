package usiaz

import "testing"

func TestChanges(t *testing.T) {
	s := []int{1}
	F(s)
	if s[0] != 7 {
		t.Fatal("got", s[0], "want 7")
	}
}
