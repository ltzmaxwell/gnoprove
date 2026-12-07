// Contracts for chain/runtime and chain/runtime/unsafe entry guards and
// read-only block queries.
assume func runtime.AssertOriginCall()

assume pure func runtime.ChainHeight() int64
  ensures result >= 0

assume pure func unsafe.CurrentRealm() realm
