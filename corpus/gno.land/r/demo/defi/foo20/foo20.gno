// foo20 is a GRC20 token contract where all the grc20.Teller methods are
// proxified with top-level functions. see also gno.land/r/demo/bar20.
// Verbatim from gno.land/r/demo/defi/foo20 but for `// @` lines; the whole
// package. init is a premise: it makes the realm's one token, mints the
// genesis supply and registers it. Each contract is the token's ledger state.
package foo20

// @ use "std/realm"
// @ use "grc20/ledger"
// @ use "ownable/owner"
import (
	"strings"

	"gno.land/p/nt/grc20/v0"
	"gno.land/p/nt/ownable/v0"
	"gno.land/p/nt/ufmt/v0"
	"gno.land/r/nt/grc20reg/v0"
)

var (
	Token         *grc20.Token
	privateLedger *grc20.PrivateLedger
	userTeller    grc20.Teller
	Ownable       = ownable.NewWithAddress("g1skl80cuz8zq3lul9pgz5pc35l2pfzgxgfpsqkx") // govdao t1 multisig
)

// init is chain setup and a premise: one token, genesis supply to Ownable,
// and the grc20reg listing.
func init(cur realm) {
	// foo20 only ever creates this one token, so id 0 can't collide.
	Token, privateLedger = grc20.NewToken("Foo", "FOO", 4, 0, cur)
	userTeller = privateLedger.CallerTeller()
	privateLedger.Mint(Ownable.Owner(), 1_000_000*10_000) // @privateLedgeristrator (1M)
	grc20reg.Register(cross(cur), Token, "")
}

// TotalSupply is the token's total supply.
// @ requires owns(Ledger(privateLedger))
// @ ensures owns(Ledger(privateLedger)) && result == gsupply(privateLedger)
func TotalSupply() int64 {
	return userTeller.TotalSupply()
}

// BalanceOf is owner's ledger balance.
// @ requires owns(Ledger(privateLedger))
// @ ensures owns(Ledger(privateLedger)) && result == gbal(privateLedger, owner)
func BalanceOf(owner address) int64 {
	return userTeller.BalanceOf(owner)
}

// Allowance is never negative.
// @ requires owns(Ledger(privateLedger))
// @ ensures owns(Ledger(privateLedger)) && result >= 0
func Allowance(owner, spender address) int64 {
	return userTeller.Allowance(owner, spender)
}

// Transfer moves amount from the caller, conserving the total supply.
// @ requires owns(Ledger(privateLedger))
// @ ensures owns(Ledger(privateLedger)) && gsupply(privateLedger) == old(gsupply(privateLedger))
func Transfer(cur realm, to address, amount int64) {
	checkErr(userTeller.Transfer(0, cur, to, amount))
}

// Approve sets an allowance and leaves the supply alone.
// @ requires owns(Ledger(privateLedger))
// @ ensures owns(Ledger(privateLedger)) && gsupply(privateLedger) == old(gsupply(privateLedger))
func Approve(cur realm, spender address, amount int64) {
	checkErr(userTeller.Approve(0, cur, spender, amount))
}

// TransferFrom spends an allowance, conserving the total supply.
// @ requires owns(Ledger(privateLedger))
// @ ensures owns(Ledger(privateLedger)) && gsupply(privateLedger) == old(gsupply(privateLedger))
func TransferFrom(cur realm, from, to address, amount int64) {
	checkErr(userTeller.TransferFrom(0, cur, from, to, amount))
}

// Faucet is distributing foo20 tokens without restriction (unsafe).
// For a real token faucet, you should take care of setting limits are asking payment.
// Faucet mints the fixed 1k (at 4 decimals) to its caller.
// @ requires owns(Ledger(privateLedger))
// @ ensures owns(Ledger(privateLedger)) && gbal(privateLedger, callerOf(cur)) == old(gbal(privateLedger, callerOf(cur))) + 10000000 && gsupply(privateLedger) == old(gsupply(privateLedger)) + 10000000
func Faucet(cur realm) {
	caller := cur.Previous().Address()
	amount := int64(1_000 * 10_000) // 1k
	checkErr(privateLedger.Mint(caller, amount))
}

// Only the owner mints; a mint adds exactly amount to the supply.
// @ requires owns(Ledger(privateLedger)) && owns(Owned(Ownable)) && callerOf(cur) == ownerOf(Ownable)
// @ ensures owns(Ledger(privateLedger)) && owns(Owned(Ownable)) && gsupply(privateLedger) == old(gsupply(privateLedger)) + amount
func Mint(cur realm, to address, amount int64) {
	Ownable.AssertOwnedBy(cur.Previous().Address())
	checkErr(privateLedger.Mint(to, amount))
}

// Only the owner burns; a burn takes exactly amount from the supply.
// @ requires owns(Ledger(privateLedger)) && owns(Owned(Ownable)) && callerOf(cur) == ownerOf(Ownable)
// @ ensures owns(Ledger(privateLedger)) && owns(Owned(Ownable)) && gsupply(privateLedger) == old(gsupply(privateLedger)) - amount
func Burn(cur realm, from address, amount int64) {
	Ownable.AssertOwnedBy(cur.Previous().Address())
	checkErr(privateLedger.Burn(from, amount))
}

// Render is the home page, a balance, or 404: never empty.
// @ ensures result != ""
func Render(path string) string {
	parts := strings.Split(path, "/")
	c := len(parts)

	switch {
	case path == "":
		return Token.RenderHome()
	case c == 2 && parts[0] == "balance":
		owner := address(parts[1])
		balance := userTeller.BalanceOf(owner)
		return ufmt.Sprintf("%d\n", balance)
	default:
		return "404\n"
	}
}

func checkErr(err error) {
	if err != nil {
		panic(err.Error())
	}
}
