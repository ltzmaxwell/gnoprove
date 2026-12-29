package hidname

import "testing"

func TestX(t *testing.T) {
	before := Get()
	X()
	if before != 0 || Get() != 5 {
		t.Fatal(before, Get())
	}
}
