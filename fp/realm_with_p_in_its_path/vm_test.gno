package pinpath

import (
	"testing"

	"gno.land/r/demo/p/cfg"
)

type V struct{}

func (V) Run() { cfg.Set(5) }

func TestVM(t *testing.T) {
	if got := F(V{}); got != 5 {
		t.Errorf("F = %d, want 5", got)
	}
}
