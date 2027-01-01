package coinskeptinanany

import (
	"chain"
	"testing"
)

func TestVM(t *testing.T) {
	if a, b := B(func() { Get().(chain.Coins)[0].Amount = 7 }); a != 5 || b != 7 {
		t.Errorf("got %v %v, want 5 7", a, b)
	}
}
