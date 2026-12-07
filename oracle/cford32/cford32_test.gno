package cford32oracle

import (
	"testing"

	"gno.land/p/nt/cford32/v0"
)

func TestPutCompactClause(t *testing.T) {
	for _, n := range []uint64{0, 1, 42, 1<<35 - 1, 1 << 35, ^uint64(0)} {
		// assume func cford32.PutCompact(n uint64) []byte
		//   ensures ownsAll(result) && len(result) >= 7 && len(result) <= cap(result)
		if b := cford32.PutCompact(n); len(b) < 7 || len(b) > cap(b) {
			t.Errorf("PutCompact(%d): len=%d cap=%d", n, len(b), cap(b))
		}
	}
}
