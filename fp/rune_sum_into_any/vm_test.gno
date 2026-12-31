package runesum

import "testing"

func TestVM(t *testing.T) {
	if got := F() == 'a'+1; got != false {
		t.Errorf("F() == 'a'+1 = %v, want false", got)
	}
}
