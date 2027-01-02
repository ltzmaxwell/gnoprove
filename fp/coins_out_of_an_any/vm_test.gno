package coinsoutofanany

import (
	"chain"
	"testing"
)

func TestVM(cur realm, t *testing.T) {
	c := chain.Coins{chain.NewCoin("ugnot", 1)}
	Set(c)
	if F(func() { c[0].Amount = 5 }) != 4 {
		t.Fatal("no")
	}
}
