package sentcoinsintheruleofatype

import (
	"chain"
	"testing"
)

func TestVM(cur realm, t *testing.T) {
	testing.SetOriginSend(chain.NewCoins(chain.NewCoin("ugnot", 5)))
	r := New()
	testing.SetOriginSend(chain.NewCoins(chain.NewCoin("ugnot", 9)))
	if got := r.F(); got != false {
		t.Errorf("got %v, want false", got)
	}
}
