// PKGPATH: gno.land/r/demo/defi/foo20
// Hardened GRC20 token realm based on gno.land/r/demo/defi/foo20/foo20.gno
// (GNO_COMMIT 7c0d7e340).
//
// Security hardening flagged by gnoprove:
//   - Upstream foo20 exports `Ownable` and `Token` as package globals, which
//     lets any importing realm hold pointers to them (borrow rule #2). Keeping
//     `admin` and `token` unexported seals the realm boundary.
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

//@ ensures token != nil && result == gsupply(privateLedger) && result >= 0
func TotalSupply() int64 {
	if token == nil {
		panic("uninitialized")
	}
	return token.TotalSupply()
}

//@ ensures token != nil && result == gbal(privateLedger, owner)
func BalanceOf(owner address) int64 {
	if token == nil {
		panic("uninitialized")
	}
	return token.BalanceOf(owner)
}

//@ ensures admin != nil && token != nil && old(token != nil) && callerOf(cur) == ownerOf(admin)
//@ ensures gsupply(privateLedger) == old(gsupply(privateLedger)) + amount
//@ ensures gbal(privateLedger, to) == old(gbal(privateLedger, to)) + amount
func Mint(cur realm, to address, amount int64) {
	if admin == nil || token == nil || amount < 0 {
		panic("invalid mint")
	}
	if !admin.OwnedBy(cur.Previous().Address()) {
		panic("unauthorized")
	}
	if err := privateLedger.Mint(to, amount); err != nil {
		panic(err.Error())
	}
}

//@ ensures admin != nil && token != nil && old(token != nil) && callerOf(cur) == ownerOf(admin)
//@ ensures gsupply(privateLedger) == old(gsupply(privateLedger)) - amount
//@ ensures gbal(privateLedger, from) == old(gbal(privateLedger, from)) - amount
func Burn(cur realm, from address, amount int64) {
	if admin == nil || token == nil || amount < 0 || amount > token.TotalSupply() {
		panic("invalid burn")
	}
	if !admin.OwnedBy(cur.Previous().Address()) {
		panic("unauthorized")
	}
	if err := privateLedger.Burn(from, amount); err != nil {
		panic(err.Error())
	}
}
