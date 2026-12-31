package oldofavariablesetinpart

import "testing"

func TestVM(t *testing.T) {
	if Field(&Box{}, V{3}) {
		t.Error("Field = true, want false")
	}
	if Elem(&Box{}, [2]int{3, 3}) {
		t.Error("Elem = true, want false")
	}
}
