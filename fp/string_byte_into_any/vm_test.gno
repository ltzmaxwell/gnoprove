package byteany

import "testing"

func TestVM(t *testing.T) {
	s := "a"
	if got := F(s) == s[0]+1; got != false {
		t.Errorf("F(s) == s[0]+1 = %v, want false", got)
	}
}
