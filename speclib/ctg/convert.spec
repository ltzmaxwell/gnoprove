// Opt-in contract for gno.land/p/leon/ctg/v0 Cosmos-to-Gno bech32 address
// converter. Every clause is restated in oracle/ctg and run on the real GnoVM.

assume func ctg.ConvertAnyToGno(addr string) (address, error)
  ensures result1 == nil ==> len(result0.String()) > 0
