package k97

import "testing"

func TestIncBreaksSecondLine(t *testing.T) {
	Inc()
	if total == 7 {
		t.Fatal("Inc left total == 7; the wrapped invariant's second line holds")
	}
}
