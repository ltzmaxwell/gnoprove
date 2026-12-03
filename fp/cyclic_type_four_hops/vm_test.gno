package f

import "testing"

func TestWSeesTheDeepWrite(t *testing.T) {
	if got := W(&Box{}); got != 99 {
		t.Fatal("W returned", got, "want 99")
	}
}
