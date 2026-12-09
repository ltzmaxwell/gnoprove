// Client contracts for gno.land/r/gnoswap/gns and gno.land/p/gnoswap/utils/v1
// used by gno.land/r/gnoswap/emission.

// Read-only getters in r/gnoswap/gns (verified single-line / pure reads, no cross-realm calls):
assume pure func gns.LastMintedTimestamp() int64
  ensures result >= 0

assume pure func gns.TotalSupply() int64
  ensures result >= 0

assume pure func gns.MintedEmissionAmount() int64
  ensures result >= 0

assume pure func gns.GetEmissionAmountPerSecondByTimestamp(timestamp int64) int64
  ensures result >= 0

// State-mutating / cross-realm calls in r/gnoswap/gns (full re-entrancy modeled):
assume func gns.MintGns(cur realm, to address) int64
  ensures result >= 0

assume func gns.Transfer(cur realm, to address, amount int64)
  ensures true

assume func gns.InitEmissionState(cur realm, createdHeight int64, startTimestamp int64)
  requires startTimestamp > 0

assume func gns.GetEmissionAmountPerSecondInRange(fromTime int64, toTime int64) ([]int64, []int64)
  ensures result0 != nil && result1 != nil
  ensures readsAll(result0, 1/2) && readsAll(result1, 1/2)
  ensures len(result0) == len(result1)

assume pure func runtime.ChainHeight() int64
  ensures result >= 0

assume func utils.FormatInt(v any) string
  ensures len(result) >= 0

assume func utils.FormatUint(v any) string
  ensures len(result) >= 0
