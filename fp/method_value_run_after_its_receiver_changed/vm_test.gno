package methodvaluerunafteritsreceiverchanged

import "testing"

func TestVM(cur realm, t *testing.T) {
	F()
	if got := Total(); got != -5 {
		t.Errorf("got %v, want -5", got)
	}
}
