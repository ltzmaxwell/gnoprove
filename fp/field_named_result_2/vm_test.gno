package fieldnamedresult2

import "testing"

func TestVM(t *testing.T) {
	if got := G() == (P{result2: 5}); got != false {
		t.Errorf("G() == (P{result2: 5}) = %v, want false", got)
	}
}
