// Client contracts for gno.land/p/aib/encoding/v0 (big-endian uint64 encoding).

assume func encoding.Uint64ToBigEndian(i uint64) []byte
  ensures result != nil && ownsAll(result) && len(result) == 8
