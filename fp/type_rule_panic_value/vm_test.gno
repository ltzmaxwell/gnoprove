package trpv

import "testing"

func TestTypeRulePanicValue(t *testing.T) {
	defer func() {
		if got := Look(recover().(*T)); got != 3 {
			t.Fatal("got", got, "want", 3)
		}
	}()
	Bad(true)
}
