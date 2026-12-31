package contractsofvaluesfromalaterfile

import "testing"

func TestVM(t *testing.T) {
	for _, f := range []func() int{Meth, Arg, Apart} {
		total = 0
		if got := f(); got != -5 {
			t.Errorf("got %d, want -5", got)
		}
	}
}
