package legs149

// @ use "bech32/bech32"

import "crypto/bech32"

// @ requires readsAll(data, 1/2)
// @ ensures  readsAll(data, 1/2)
// @ ensures  err == nil ==> len(enc) >= len(hrp)
func Encode(hrp string, data []byte) (enc string, err error) {
	return bech32.Encode(hrp, data)
}
