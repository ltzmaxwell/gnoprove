package requiresmetbynooneinasort

import "testing"

func TestVM(cur realm, t *testing.T) {
	if got := F(cross(cur)); got != -1 {
		t.Errorf("got %v, want -1", got)
	}
}
