// Core chain.Coin, chain.Coins, and address derivation helpers; every clause
// is restated in oracle/chain and run on the real GnoVM.

assume pure func chain.NewCoin(denom string, amount int64) chain.Coin
  ensures result.Denom == denom && result.Amount == amount

assume pure func (c chain.Coin) IsPositive() bool
  ensures result == (c.Amount > 0)

assume pure func (c chain.Coin) IsNegative() bool
  ensures result == (c.Amount < 0)

assume pure func (c chain.Coin) IsZero() bool
  ensures result == (c.Amount == 0)

assume pure func (c chain.Coin) String() string
  ensures len(result) >= 0


assume pure func (cz chain.Coins) String() string
  ensures len(result) >= 0

assume pure func (cz chain.Coins) IsZero() bool
  ensures true

assume func (cz chain.Coins) Add(b chain.Coins) chain.Coins
  ensures true

assume pure func chain.CoinDenom(pkgPath string, coinName string) string
  ensures len(result) >= 0

assume pure func chain.PackageAddress(pkgPath string) address
  ensures len(result) >= 0
