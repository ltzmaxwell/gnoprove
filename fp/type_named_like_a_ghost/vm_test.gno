package typenamedlikeaghost

import "testing"

func TestVM(t *testing.T) {
	k := 300
	if got := F(300) == int(lim(k)); got != false {
		t.Errorf("F(300) == int(lim(k)) = %v, want false", got)
	}
}
