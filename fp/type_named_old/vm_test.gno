package typenamedold

import "testing"

func TestVM(t *testing.T) {
	k := 300
	if got := int(F(300)) == int(old(k)); got != false {
		t.Errorf("int(F(300)) == int(old(k)) = %v, want false", got)
	}
}
