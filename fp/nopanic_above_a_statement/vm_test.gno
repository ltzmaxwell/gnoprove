package naas141

import "testing"

func TestNopanicAboveAStatement(t *testing.T) {
	defer func() {
		if r := recover(); r != "seven" {
			t.Fatal("got", r, "want", "seven")
		}
	}()
	F(7)
	t.Fatal("no panic")
}
