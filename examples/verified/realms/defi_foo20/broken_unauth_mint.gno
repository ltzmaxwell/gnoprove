// PKGPATH: gno.land/r/demo/defi/foo20
//@ use "grc20/ledger"
//@ use "ownable/owner"
//@ invariant (admin != nil ==> Owned(admin)) && (token != nil ==> owns(token.id) && owns(token.name) && owns(token.symbol) && owns(token.decimals) && owns(token.ledger) && owns(token.origRealm) && Ledger(privateLedger) && gsupply(privateLedger) >= 0 && token.ledger == privateLedger)
package foo20

import (
	"gno.land/p/nt/grc20/v0"
	"gno.land/p/nt/ownable/v0"
)

var (
	token         *grc20.Token
	privateLedger *grc20.PrivateLedger
	admin         *ownable.Ownable
)

func init(cur realm) {
	admin = ownable.NewWithAddress("g1skl80cuz8zq3lul9pgz5pc35l2pfzgxgfpsqkx")
	token, privateLedger = grc20.NewToken("Foo", "FOO", 4, 0, cur)
	if err := privateLedger.Mint(admin.Owner(), 1_000_000*10_000); err != nil {
		panic(err.Error())
	}
}

//@ ensures admin != nil && token != nil && old(token != nil) && callerOf(cur) == ownerOf(admin)
//@ ensures gsupply(privateLedger) == old(gsupply(privateLedger)) + amount
func Mint(cur realm, to address, amount int64) {
	if admin == nil || token == nil || amount < 0 {
		panic("invalid mint")
	}
	// BUG: missing admin.OwnedBy(cur.Previous().Address()) — anyone can mint!
	if err := privateLedger.Mint(to, amount); err != nil {
		panic(err.Error())
	}
}
