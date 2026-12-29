package ltin150

// @ use "grc721/core"

import "gno.land/p/nt/grc721/v0"

// @ ensures result != nil
func Token() *grc721.Token {
	led := &grc721.PrivateLedger{}
	return led.ReadToken()
}
