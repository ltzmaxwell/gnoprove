package halfwaythroughafunctionvaluealibrarymade

import "testing"

func TestVM(cur realm, t *testing.T) {
	Do(cross(cur))
	if got := Total(); got != 5 {
		t.Errorf("got %v, want 5", got)
	}
}
