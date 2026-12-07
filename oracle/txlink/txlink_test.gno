package txlinkoracle

import (
	"testing"

	"gno.land/p/moul/txlink/v0"
)

func TestRealmCallClause(t *testing.T) {
	for _, r := range []txlink.Realm{"", "gno.land/r/demo/foo"} {
		for _, fn := range []string{"", "Mint", "Transfer"} {
			args := []string{"to", "g1alice", "amount", "10"}
			// assume func (r txlink.Realm) Call(fn string, args []string) string
			//   requires readsAll(args, 1/4)
			//   ensures  readsAll(args, 1/4)
			//   ensures  len(result) >= 11 + len(fn)
			if got := r.Call(fn, args...); len(got) < 11+len(fn) {
				t.Errorf("Realm(%q).Call(%q) = %q (len %d)", string(r), fn, got, len(got))
			}
		}
	}
}
