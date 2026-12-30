package requiresmetbynoonethroughaninterface

import "testing"

func TestVM(cur realm, t *testing.T) {
	F()
	if got := total; got != -5 {
		t.Errorf("got %v, want -5", got)
	}
}
