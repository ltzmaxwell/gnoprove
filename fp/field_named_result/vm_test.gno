package fieldnamedresult

import "testing"

func TestVM(t *testing.T) {
	if got := G() == (P{result: 5}); got != false {
		t.Errorf("G() == (P{result: 5}) = %v, want false", got)
	}
}
