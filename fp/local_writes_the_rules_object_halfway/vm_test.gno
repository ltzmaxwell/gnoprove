package localwritestherulesobjecthalfway

import "testing"

func TestVM(cur realm, t *testing.T) {
	Do(cross(cur), func(r R) {
		defer func() { recover() }()
		r.Run()
	})
	if got := Total(); got != 5 {
		t.Errorf("got %v, want 5", got)
	}
}
