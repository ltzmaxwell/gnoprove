package rulekeptafteralibrarywritesahiddenfield

import "testing"

func TestVM(cur realm, t *testing.T) {
	if got := F(cross(cur)); got != 5 {
		t.Errorf("got %v, want 5", got)
	}
}
