package oldofavariablesetinbrackets

import "testing"

func TestVM(t *testing.T) {
	if Paren([]int{1}, []int{1, 2}) {
		t.Error("Paren = true, want false")
	}
	if Inc(&Box{}, 3) {
		t.Error("Inc = true, want false")
	}
}
