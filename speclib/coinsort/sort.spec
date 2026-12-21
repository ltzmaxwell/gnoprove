// Opt-in contract for gno.land/p/leon/coinsort/v0 in-place coin balance sort.
// Every clause is restated in oracle/coinsort and run on the real GnoVM.

assume func coinsort.SortByBalance(coins chain.Coins)
  requires ownsAll(coins)
  ensures  ownsAll(coins) && len(coins) == old(len(coins)) && cap(coins) == old(cap(coins))
