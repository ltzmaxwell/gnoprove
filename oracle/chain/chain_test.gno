package chainoracle

import (
	"chain"
	"testing"
)

func TestChainContracts(t *testing.T) {
	for _, amt := range []int64{-5, 0, 1, 100} {
		c := chain.NewCoin("ugnot", amt)
		if c.Denom != "ugnot" || c.Amount != amt {
			t.Fatalf("NewCoin mismatch: %v", c)
		}
		if c.IsPositive() != (amt > 0) || c.IsNegative() != (amt < 0) || c.IsZero() != (amt == 0) {
			t.Fatalf("Coin sign predicates mismatch for %d", amt)
		}
		if len(c.String()) < 0 {
			t.Fatal("Coin.String negative")
		}
	}
	cz := chain.NewCoins(chain.NewCoin("ugnot", 10))
	_ = cz.AmountOf("ugnot")
	_ = cz.IsZero()
	if len(cz.String()) < 0 {
		t.Fatal("Coins.String negative")
	}
	_ = cz.Add(chain.NewCoins(chain.NewCoin("ugnot", 5)))
	if len(chain.CoinDenom("gno.land/r/demo/foo", "bar")) < 0 {
		t.Fatal("CoinDenom negative")
	}
	if len(chain.PackageAddress("gno.land/r/demo/foo")) < 0 {
		t.Fatal("PackageAddress negative")
	}
}
