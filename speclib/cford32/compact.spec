// Contract for gno.land/p/nt/cford32/v0.PutCompact: allocates and returns a
// fresh compact base32 byte slice (7 or 13 bytes) for n.
assume func cford32.PutCompact(n uint64) []byte
  ensures ownsAll(result) && len(result) >= 7 && len(result) <= cap(result)
