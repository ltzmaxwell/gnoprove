package origsendoracle

import (
	"chain"
	"chain/runtime/unsafe"
	"testing"
)

func TestOrigSendOracle(t *testing.T) {
	c := chain.NewCoins(chain.NewCoin("ugnot", 42))
	// assume pure func (c chain.Coins) AmountOf(denom string) int64
	//   ensures result >= 0
	if got := c.AmountOf("ugnot"); got < 0 || got != 42 {
		t.Fatalf("AmountOf(ugnot) = %d", got)
	}
	if got := c.AmountOf("missing"); got < 0 || got != 0 {
		t.Fatalf("AmountOf(missing) = %d", got)
	}
	// assume pure func unsafe.OriginSend() chain.Coins
	//   ensures forall d string :: {result.AmountOf(d)} result.AmountOf(d) >= 0
	if s := unsafe.OriginSend(); s.AmountOf("ugnot") < 0 || s.AmountOf("other") < 0 {
		t.Fatalf("OriginSend negative amount")
	}
}
