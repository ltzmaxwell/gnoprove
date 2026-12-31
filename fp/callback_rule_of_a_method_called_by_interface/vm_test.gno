package callbackruleofamethodcalledbyinterface

import "testing"

func TestVM(cur realm, t *testing.T) {
	if got := F(5); got != -5 {
		t.Errorf("got %v, want -5", got)
	}
}
