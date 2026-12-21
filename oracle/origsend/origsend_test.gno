package origsendoracle

import (
	"chain"
	"chain/runtime/unsafe"
	"testing"
)

func TestOrigSendOracle(t *testing.T) {
	c := chain.NewCoins(chain.NewCoin("ugnot", 42))
	// assume pure func (c chain.Coins) AmountOf(denom string) int64
	if got := c.AmountOf("ugnot"); got != 42 || got != c.AmountOf("ugnot") {
		t.Fatalf("AmountOf(ugnot) = %d", got)
	}
	if got := c.AmountOf("missing"); got != 0 {
		t.Fatalf("AmountOf(missing) = %d", got)
	}
	// Negative coins are allowed in arbitrary chain.Coins values.
	if neg := (chain.Coins{{"ugnot", -5}}).AmountOf("ugnot"); neg != -5 {
		t.Fatalf("negative AmountOf(ugnot) = %d", neg)
	}
	// assume pure func unsafe.OriginSend() chain.Coins
	//   ensures forall d string :: {result.AmountOf(d)} result.AmountOf(d) >= 0
	if s := unsafe.OriginSend(); s.AmountOf("ugnot") < 0 || s.AmountOf("other") < 0 {
		t.Fatalf("OriginSend negative amount")
	}
}
