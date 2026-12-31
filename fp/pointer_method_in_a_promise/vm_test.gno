package witness

import "testing"

func TestVM(t *testing.T) {
	s := &S{}
	if !Empty(s) || s.m.IsNil() {
		t.Fatal("the promise of Empty holds")
	}
}
