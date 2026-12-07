package grc20regoracle

import (
	"testing"

	"gno.land/p/nt/grc20/v0"
	"gno.land/r/nt/grc20reg/v0"
)

func TestRegisterClause(cur realm, t *testing.T) {
	func(cur realm) {
		tok, _ := grc20.NewToken("OracleReg", "OREG", 0, 0, cur)
		// assume func grc20reg.Register(cur realm, token *grc20.Token, slug string) string
		//   requires token != nil
		//   requires acc(token.id, wildcard) && acc(token.name, wildcard) && acc(token.symbol, wildcard)
		//   requires acc(token.decimals, wildcard) && acc(token.ledger, wildcard) && acc(token.origRealm, wildcard)
		if key := grc20reg.Register(cross(cur), tok, "oreg"); key == "" {
			t.Error("Register returned empty key")
		}
	}(cross(cur))
}
