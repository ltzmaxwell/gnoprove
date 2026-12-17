// Opt-in slice-permission contract for banker.Banker.GetCoins: declares
// GetCoins as a non-pure method that returns a fresh owned chain.Coins slice
// so callers can range over or sort the returned slice (e.g. r/gnoland/coins)
// without loading pure validCoins/AmountOf from chain/banker.
// Every clause is restated in oracle/banker_slice and run on the real GnoVM.

assume func banker.NewReadonlyBanker() *banker.Banker
  ensures result != nil

assume func (b banker.Banker) GetCoins(addr address) chain.Coins
  ensures ownsAll(result) && len(result) >= 0 && len(result) <= cap(result)
  raw ensures res0.slice_off >= 0
