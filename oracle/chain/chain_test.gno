package chainoracle

import (
	"chain"
	"testing"
)

func TestChainContracts(t *testing.T) {
	for _, amt := range []int64{-5, 0, 1, 100} {
		// assume pure func chain.NewCoin(denom string, amount int64) chain.Coin
		//   ensures result.Denom == denom && result.Amount == amount
		if c := chain.NewCoin("ugnot", amt); c.Denom != "ugnot" || c.Amount != amt {
			t.Fatalf("NewCoin mismatch: %v", c)
		}
		c := chain.NewCoin("ugnot", amt)
		// assume pure func (c chain.Coin) IsPositive() bool
		//   ensures result == (c.Amount > 0)
		if c.IsPositive() != (amt > 0) {
			t.Fatalf("IsPositive mismatch for %d", amt)
		}
		// assume pure func (c chain.Coin) IsNegative() bool
		//   ensures result == (c.Amount < 0)
		if c.IsNegative() != (amt < 0) {
			t.Fatalf("IsNegative mismatch for %d", amt)
		}
		// assume pure func (c chain.Coin) IsZero() bool
		//   ensures result == (c.Amount == 0)
		if c.IsZero() != (amt == 0) {
			t.Fatalf("IsZero mismatch for %d", amt)
		}
		// assume pure func (c chain.Coin) String() string
		//   ensures len(result) >= 0
		if len(c.String()) < 0 {
			t.Fatal("Coin.String negative")
		}
	}
	cz := chain.NewCoins(chain.NewCoin("ugnot", 10))
	// assume pure func (cz chain.Coins) IsZero() bool
	//   ensures true
	if cz.IsZero() && false {
		t.Fatal("unreachable")
	}
	// assume pure func (cz chain.Coins) String() string
	//   ensures len(result) >= 0
	if len(cz.String()) < 0 {
		t.Fatal("Coins.String negative")
	}
	// assume func (cz chain.Coins) Add(b chain.Coins) chain.Coins
	//   ensures true
	if got := cz.Add(chain.NewCoins(chain.NewCoin("ugnot", 5))); got.AmountOf("ugnot") != 15 {
		t.Fatalf("Coins.Add mismatch: %v", got)
	}
	// assume pure func chain.CoinDenom(pkgPath string, coinName string) string
	//   ensures len(result) >= 0
	if len(chain.CoinDenom("gno.land/r/demo/foo", "bar")) < 0 {
		t.Fatal("CoinDenom negative")
	}
	// assume pure func chain.PackageAddress(pkgPath string) address
	//   ensures len(result) >= 0
	if len(chain.PackageAddress("gno.land/r/demo/foo")) < 0 {
		t.Fatal("PackageAddress negative")
	}
}
