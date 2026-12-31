package oldofachangedslice

import "testing"

func TestVM(t *testing.T) {
	if Grown([]int{1}, []int{1, 2}) {
		t.Error("Grown = true, want false")
	}
	if Keys(map[string]int{"a": 1}, map[string]int{"b": 1}) {
		t.Error("Keys = true, want false")
	}
}
