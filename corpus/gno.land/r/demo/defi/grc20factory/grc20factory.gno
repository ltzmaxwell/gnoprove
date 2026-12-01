// Verbatim from gno.land/r/demo/defi/grc20factory but for `// @` lines. Left out: the pager
// (it hands &instances to foreign code) with ListTokens, Render and renderHome, and the six
// teller wrappers (a call through grc20.Teller may re-enter while the tree is held); since T104
// HasAddr, renderToken and renderBalance, which read the handed-out token no invariant covers now.
package grc20factory

import (
	"gno.land/p/moul/md/v0"
	"gno.land/p/nt/avl/v0"
	"gno.land/p/nt/grc20/v0"
	"gno.land/p/nt/mux/v0"
	"gno.land/p/nt/ownable/v0"
	"gno.land/p/nt/seqid/v0"
	"gno.land/p/nt/ufmt/v0"
	"gno.land/r/nt/grc20reg/v0"
)

// @ use "avl/objects" instance
// @ use "grc20/token"

// T104: the two invariants over inst.token are dropped: Bank hands the token out, so a holder
// may change it between transactions (borrow rule #2; oracle/T104_CLAIMS_DIFF)

var (
	instances   avl.Tree // symbol -> *instance
	nextTokenID seqid.ID
)

type instance struct {
	token  *grc20.Token
	ledger *grc20.PrivateLedger
	admin  *ownable.Ownable
	faucet int64 // per-request amount. disabled if 0.
}

// T103: the new token's listing, name and symbol no longer prove (NewWithAdmin's realm call re-enters)
func New(cur realm, name, symbol string, decimals int, initialMint, faucet int64) {
	caller := cur.Previous().Address()
	NewWithAdmin(cur, name, symbol, decimals, initialMint, faucet, caller)
}

// @ ensures !old(held(instances, symbol))
// T103: held(instances, symbol), the token's name and symbol, and every older listing kept no longer
// prove: grc20reg.Register is a realm call, which re-enters (oracle/T103_CLAIMS_DIFF)
func NewWithAdmin(cur realm, name, symbol string, decimals int, initialMint, faucet int64, admin address) {
	exists := instances.Has(symbol)
	if exists {
		panic("token already exists")
	}

	token, ledger := grc20.NewToken(name, symbol, decimals, nextTokenID.Next(), cur)
	if initialMint > 0 {
		ledger.Mint(admin, initialMint)
	}

	inst := instance{
		token:  token,
		ledger: ledger,
		admin:  ownable.NewWithAddress(admin),
		faucet: faucet,
	}
	instances.Set(symbol, &inst)

	grc20reg.Register(cross(cur), token, symbol)
}

// @ ensures held(instances, symbol) && result == object(instances, symbol).token
// T104: tokSymbol(result) == symbol dropped with the invariant it came from
func Bank(symbol string) *grc20.Token {
	inst := mustGetInstance(symbol)
	return inst.token
}

// faucet.
func Faucet(cur realm, symbol string) {
	inst := mustGetInstance(symbol)
	if inst.faucet == 0 {
		panic("faucet disabled for this token")
	}
	// FIXME: add limits?
	// FIXME: add payment in gnot?
	caller := cur.Previous().Address()
	checkErr(inst.ledger.Mint(caller, inst.faucet))
}

func Mint(cur realm, symbol string, to address, amount int64) {
	inst := mustGetInstance(symbol)
	inst.admin.AssertOwnedBy(cur.Previous().Address())
	checkErr(inst.ledger.Mint(to, amount))
}

func Burn(cur realm, symbol string, from address, amount int64) {
	inst := mustGetInstance(symbol)
	inst.admin.AssertOwnedBy(cur.Previous().Address())
	checkErr(inst.ledger.Burn(from, amount))
}

// instance admin functionality
func DropInstanceOwnership(cur realm, symbol string) {
	inst := mustGetInstance(symbol)
	checkErr(inst.admin.DropOwnership(0, cur))
}

func TransferInstanceOwnership(cur realm, symbol string, newOwner address) {
	inst := mustGetInstance(symbol)
	checkErr(inst.admin.TransferOwnership(0, cur, newOwner))
}

// @ ensures held(instances, symbol) && result == object(instances, symbol)
func mustGetInstance(symbol string) *instance {
	t := instances.Get(symbol)
	if t == nil {
		panic("token instance does not exist")
	}
	return t.(*instance)
}

func checkErr(err error) {
	if err != nil {
		panic(err.Error())
	}
}
