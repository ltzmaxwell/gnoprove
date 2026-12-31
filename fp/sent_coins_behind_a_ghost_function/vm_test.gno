package sentcoinsbehindaghostfunction

import (
	"chain"
	"testing"
)

func TestVM(cur realm, t *testing.T) {
	testing.SetOriginSend(chain.NewCoins(chain.NewCoin("ugnot", 5)))
	Set()
	testing.SetOriginSend(chain.NewCoins(chain.NewCoin("ugnot", 9)))
	if got := F(); got != false {
		t.Errorf("got %v, want false", got)
	}
}
