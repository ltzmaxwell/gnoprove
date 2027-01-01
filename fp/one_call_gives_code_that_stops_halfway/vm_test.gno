package onecallgivescodethatstopshalfway

import "testing"

func TestVM(cur realm, t *testing.T) {
	F(cross(cur), 5)
	if got := Total(); got != 5 {
		t.Errorf("got %v, want 5", got)
	}
}
