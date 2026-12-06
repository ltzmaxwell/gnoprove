// Contracts for chain/runtime helpers:
// - AssertOriginCall panics unless invoked directly by a user transaction.
// - ChainHeight returns the current non-negative block height.
assume func runtime.AssertOriginCall()

assume pure func runtime.ChainHeight() int64
  ensures result >= 0
