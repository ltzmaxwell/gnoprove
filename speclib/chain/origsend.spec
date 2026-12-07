// Contracts for chain/runtime/unsafe.OriginSend and (chain.Coins).AmountOf
// for realms that inspect attached coins without importing chain/banker.
// Every clause is restated in oracle/origsend and run on the real GnoVM.

assume pure func (c chain.Coins) AmountOf(denom string) int64
  ensures result >= 0

assume pure func unsafe.OriginSend() chain.Coins
  ensures forall d string :: {result.AmountOf(d)} result.AmountOf(d) >= 0
