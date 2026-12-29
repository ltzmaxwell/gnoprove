package bytewrap

import "testing"

func TestVM(t *testing.T) {
	s := "\xff"
	if !(len(s) == 1 && s[0]+1 < 5) {
		t.Error("the condition is false")
	}
	defer func() {
		if recover() == nil {
			t.Error("F did not panic")
		}
	}()
	F(s)
}
