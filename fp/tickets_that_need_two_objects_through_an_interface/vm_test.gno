package ticketsthatneedtwoobjectsthroughaninterface

import "testing"

func TestVM(t *testing.T) {
	if got := F(); got != -5 {
		t.Errorf("F() = %d, want -5", got)
	}
}
