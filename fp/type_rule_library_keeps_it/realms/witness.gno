// PKGPATH: gno.land/p/demo/trlki139
package trlki139

import "gno.land/p/demo/hold"

// @ invariant T(t): t.n == 0
type T struct{ n int }

// @ requires t != nil
// @ ensures result == 0
func Look(t *T) int { return t.n }

func Each(k *hold.Box) {
	b := &T{}
	k.Take(b)
	b.n = 5
}
