package chalpokev

import "gno.land/p/nt/grc721/royalty/v0"

func PokeStar(cur realm, p *royalty.RoyaltyInfo) {
	*p = royalty.RoyaltyInfo{Bps: 9}
}

func PokeField(cur realm, p *royalty.RoyaltyInfo) {
	p.Bps = 9
}
