package callbackruleoverstringsmeetsalistofnumbers

import "testing"

func TestVM(t *testing.T) {
	if got := B(func(a int) int { return a }); got != 3 {
		t.Errorf("got %v, want 3", got)
	}
}
