// Verbatim from gno.land/r/gnoland/wugnot, the replay's realm: its ledger
// paths (Deposit, Withdraw and the two getters), with the replay's `// @`
// lines. Render and the teller calls are left out. The grc20 calls take
// grc20/ledger's contracts, which oracle/grc20 runs on the VM.
// The replay's teller calls carry no exhale/raw-inhale of Tok: the
// translator's assert and re-inhale at a re-entering call replace them.
// T104: Tok(Token, adm) left the invariant (Token is an exported variable, Ew): each entry owes it.
// @ invariant owns(Bank())
package wugnot

import (
	"chain"
	"chain/banker"
	"chain/runtime"
	"chain/runtime/unsafe"

	"gno.land/p/nt/grc20/v0"
	"gno.land/p/nt/ufmt/v0"
	"gno.land/r/nt/grc20reg/v0"
)

// @ use "grc20/ledger"
// @ use "std/realm"
// @ use "chain/banker"

/*@
predicate Tok(t *grc20.Token, l *grc20.PrivateLedger) {
  acc(t.id, 1/2) && acc(t.name, 1/2) && acc(t.symbol, 1/2) && acc(t.decimals, 1/2) &&
  acc(t.ledger, 1/2) && acc(t.origRealm, 1/2) && t.ledger == l && acc(Ledger(l))
}

pure func wbal(t *grc20.Token, l *grc20.PrivateLedger, a address) int
  requires acc(Tok(t, l), wildcard)
{ unfolding acc(Tok(t, l), wildcard) in gbal(l, a) }

pure func wsupply(t *grc20.Token, l *grc20.PrivateLedger) int
  requires acc(Tok(t, l), wildcard)
{ unfolding acc(Tok(t, l), wildcard) in gsupply(l) }
@*/
var (
	Token *grc20.Token
	adm   *grc20.PrivateLedger
)

const (
	ugnotMinDeposit  int64 = 1000
	wugnotMinDeposit int64 = 1
)

// @ ensures Tok(Token, adm)
func init(cur realm) {
	// wugnot only ever creates this one token, so id 0 can't collide.
	Token, adm = grc20.NewToken("wrapped GNOT", "wugnot", 0, 0, cur)
	// @ fold Tok(Token, adm)
	grc20reg.Register(cross(cur), Token, "")
}

// assumed at entry: Token left the realm (exported variable, handed to grc20reg.Register); only grc20's own methods can write it (borrow rule #2) and each keeps Tok; a type invariant checks this from T105
// @ requires Tok(Token, adm)
// @ ensures  Tok(Token, adm)
// @ ensures wsupply(Token, adm) - old(wsupply(Token, adm)) >= ugnotMinDeposit
// @ ensures wbal(Token, adm, callerOf(cur)) - old(wbal(Token, adm, callerOf(cur))) == wsupply(Token, adm) - old(wsupply(Token, adm))
func Deposit(cur realm) {
	// Prevent cross-realm MITM: without this, an intermediary could
	// deposit on behalf of the caller and mint wugnot to itself
	// instead of the actual sender.
	runtime.AssertOriginCall()
	caller := cur.Previous().Address()
	sent := unsafe.OriginSend()
	amount := sent.AmountOf("ugnot")

	require(int64(amount) >= ugnotMinDeposit, ufmt.Sprintf("Deposit below minimum: %d/%d ugnot.", amount, ugnotMinDeposit))

	// @ unfold Tok(Token, adm)
	checkErr(adm.Mint(caller, int64(amount)))
	// @ fold Tok(Token, adm)
}

// @ requires Tok(Token, adm)
// @ ensures  Tok(Token, adm)
// @ ensures amount >= wugnotMinDeposit
// @ ensures amount <= old(wbal(Token, adm, callerOf(cur)))
// @ ensures wbal(Token, adm, callerOf(cur)) == old(wbal(Token, adm, callerOf(cur))) - amount
// @ ensures wsupply(Token, adm) == old(wsupply(Token, adm)) - amount
func Withdraw(cur realm, amount int64) {
	runtime.AssertOriginCall()
	require(amount >= wugnotMinDeposit, ufmt.Sprintf("Deposit below minimum: %d/%d wugnot.", amount, wugnotMinDeposit))

	caller := cur.Previous().Address()
	pkgaddr := cur.Address()
	// @ unfold Tok(Token, adm)
	callerBal := Token.BalanceOf(caller)
	require(amount <= callerBal, ufmt.Sprintf("Insufficient balance: %d available, %d needed.", callerBal, amount))

	// send swapped ugnots to qcaller
	stdBanker := banker.NewBanker(banker.BankerTypeRealmSend, cur)
	send := chain.Coins{{"ugnot", int64(amount)}}
	stdBanker.SendCoins(pkgaddr, caller, send)
	checkErr(adm.Burn(caller, amount))
	// @ fold Tok(Token, adm)
}

// @ requires Tok(Token, adm)
// @ ensures  Tok(Token, adm)
// @ ensures result == wsupply(Token, adm)
func TotalSupply() int64 {
	// @ unfold Tok(Token, adm)
	// @ after fold Tok(Token, adm)
	return Token.TotalSupply()
}

// @ requires Tok(Token, adm)
// @ ensures  Tok(Token, adm)
// @ ensures result == wbal(Token, adm, owner)
func BalanceOf(owner address) int64 {
	// @ unfold Tok(Token, adm)
	// @ after fold Tok(Token, adm)
	return Token.BalanceOf(owner)
}

// @ ensures condition
func require(condition bool, msg string) {
	if !condition {
		panic(msg)
	}
}

// @ ensures err == nil
func checkErr(err error) {
	if err != nil {
		panic(err)
	}
}
