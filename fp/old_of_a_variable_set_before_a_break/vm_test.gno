package oldofavariablesetbeforeabreak

import "testing"

func TestVM(t *testing.T) {
	if Broken([]int{1}, []int{1, 2}, true) {
		t.Error("Broken = true, want false")
	}
	if Go(&Box{}, 3, true) {
		t.Error("Go = true, want false")
	}
}
