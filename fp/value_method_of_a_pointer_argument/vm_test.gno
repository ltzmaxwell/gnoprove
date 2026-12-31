package valuemethodo

import "testing"

func TestVM(t *testing.T) {
	if got := T1(); got != false {
		t.Errorf("got %v, want false", got)
	}
}
