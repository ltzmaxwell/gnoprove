// PKGPATH: gno.land/r/gnoprove/realms/chalgetv

// Over-strict candidates: V writes its own objects the VM lets it write.
package chalgetv

import "gno.land/p/nt/grc721/royalty/v0"

var box = &royalty.RoyaltyInfo{Bps: 1}

var last int64

func get() *royalty.RoyaltyInfo {
	return box
}

func ViaGetter(cur realm) {
	b := get()
	b.Bps = 2
}

func helper(p *royalty.RoyaltyInfo) {
	p.Bps = 3
}

func ViaHelper(cur realm) {
	r := &royalty.RoyaltyInfo{}
	helper(r)
}

func InLoop(cur realm) {
	r := &royalty.RoyaltyInfo{}
	for i := 0; i < 3; i++ {
		r.Bps = int64(i)
		if i == 1 {
			r = &royalty.RoyaltyInfo{}
		}
	}
}
