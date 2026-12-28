// Opt-in contracts for crypto/bech32.ConvertBits and Encode used by address
// derivation helpers (p/nt/testutils/v0, etc.). oracle/bech32 runs both on VM.
// Encode adds "1" and 6 characters; hrp itself may get shorter in lower case.
assume func bech32.ConvertBits(data []byte, frombits byte, tobits byte, pad bool) ([]byte, error)
  requires readsAll(data, 1/2)
  ensures  readsAll(data, 1/2)
  ensures  result1 == nil ==> ownsAll(result0) && len(result0) >= 0 && len(result0) <= cap(result0)

assume func bech32.Encode(hrp string, data []byte) (string, error)
  requires readsAll(data, 1/2)
  ensures  readsAll(data, 1/2)
  ensures  result1 == nil ==> len(result0) >= 7
