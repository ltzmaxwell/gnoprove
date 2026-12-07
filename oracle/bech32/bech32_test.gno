package bech32oracle

import (
	"crypto/bech32"
	"testing"
)

func TestBech32ClausesHoldOnTheMachine(t *testing.T) {
	data := []byte("01234567890123456789")
	var conv []byte
	var err error
	// assume func bech32.ConvertBits(data []byte, frombits byte, tobits byte, pad bool) ([]byte, error)
	//   requires readsAll(data, 1/2)
	//   ensures  readsAll(data, 1/2)
	//   ensures  result1 == nil ==> ownsAll(result0) && len(result0) >= 0 && len(result0) <= cap(result0)
	if conv, err = bech32.ConvertBits(data, 8, 5, true); err != nil || len(conv) < 0 || len(conv) > cap(conv) {
		t.Fatalf("ConvertBits failed: err=%v len=%d cap=%d", err, len(conv), cap(conv))
	}
	// assume func bech32.Encode(hrp string, data []byte) (string, error)
	//   requires readsAll(data, 1/2)
	//   ensures  readsAll(data, 1/2)
	//   ensures  result1 == nil ==> len(result0) >= len(hrp)
	if enc, err := bech32.Encode("g", conv); err != nil || len(enc) < 1 {
		t.Fatalf("Encode failed: err=%v enc=%q", err, enc)
	}
}
