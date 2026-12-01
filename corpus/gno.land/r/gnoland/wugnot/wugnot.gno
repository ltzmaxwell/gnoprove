// @ invariant owns(Bank())
package wugnot

import (
	"chain"
	"chain/banker"
	"chain/runtime"
	"chain/runtime/unsafe"
	"strings"

	"gno.land/p/nt/grc20/v0"
	"gno.land/p/nt/ufmt/v0"
	"gno.land/r/nt/grc20reg/v0"
)

// @ use "wugnot/grc20"
// @ use "std/realm"
// @ use "chain/banker"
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

// @ requires Tok(Token, adm) // assumed at entry: Token left the realm (exported variable, handed to grc20reg.Register); only grc20's own methods can write it (borrow rule #2) and each keeps Tok; a type invariant checks this from T105
// @ ensures  Tok(Token, adm)
// @ ensures wsupply(Token, adm) - old(wsupply(Token, adm)) >= ugnotMinDeposit
// @ ensures wsupply(Token, adm) - old(wsupply(Token, adm)) == sentUgnot()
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

	// @ raw assume wsupply(globals().glob_Token, globals().glob_adm) + sentUgnot() <= ugnot(vault()) // the ugnot this message sent reached wugnot after its backing last held
	// @ unfold Tok(Token, adm)
	checkErr(adm.Mint(caller, int64(amount)))
	// @ fold Tok(Token, adm)
}

// @ requires Tok(Token, adm) // assumed at entry: Token left the realm (exported variable, handed to grc20reg.Register); only grc20's own methods can write it (borrow rule #2) and each keeps Tok; a type invariant checks this from T105
// @ ensures  Tok(Token, adm)
// @ ensures amount >= wugnotMinDeposit
// @ ensures amount <= old(wbal(Token, adm, callerOf(cur)))
// @ ensures wbal(Token, adm, callerOf(cur)) == old(wbal(Token, adm, callerOf(cur))) - amount
// @ ensures wsupply(Token, adm) == old(wsupply(Token, adm)) - amount
// @ ensures callerOf(cur) != vault() ==> ugnot(vault()) == old(ugnot(vault())) - amount
func Withdraw(cur realm, amount int64) {
	runtime.AssertOriginCall()
	require(amount >= wugnotMinDeposit, ufmt.Sprintf("Deposit below minimum: %d/%d wugnot.", amount, wugnotMinDeposit))

	caller := cur.Previous().Address()
	pkgaddr := cur.Address()
	// @ raw assume pkgaddr == vault() // cur is wugnot's own frame, so its address is the one holding wugnot's ugnot
	// @ raw assume amount <= ugnot(pkgaddr) // the amount withdrawn is backed by the vault's ugnot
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

// @ requires Tok(Token, adm) // assumed at entry: Token left the realm (exported variable, handed to grc20reg.Register); only grc20's own methods can write it (borrow rule #2) and each keeps Tok; a type invariant checks this from T105
// @ ensures  Tok(Token, adm)
func Render(path string) string {
	parts := strings.Split(path, "/")
	// @ raw inhale acc(parts.slice_arr, 1/2) && acc(parts.slice_off, 1/2) && acc(parts.slice_len, 1/2) && acc(parts.slice_cap, 1/2) && 0 <= parts.slice_off && 0 <= parts.slice_len && parts.slice_len <= parts.slice_cap && (forall k: Int :: { aloc(parts.slice_arr, k) } parts.slice_off <= k && k < parts.slice_off + parts.slice_cap ==> acc(aloc(parts.slice_arr, k).elem_Str, 1/2)) // strings.Split returns a fresh slice
	c := len(parts)

	// @ unfold Tok(Token, adm)
	switch {
	case path == "":
		// @ after fold Tok(Token, adm)
		return Token.RenderHome()
	case c == 2 && parts[0] == "balance":
		owner := address(parts[1])
		balance := Token.BalanceOf(owner)
		// @ fold Tok(Token, adm)
		return ufmt.Sprintf("%d", balance)
	default:
		// @ fold Tok(Token, adm)
		return "404"
	}
}

// @ requires Tok(Token, adm) // assumed at entry: Token left the realm (exported variable, handed to grc20reg.Register); only grc20's own methods can write it (borrow rule #2) and each keeps Tok; a type invariant checks this from T105
// @ ensures  Tok(Token, adm)
// @ ensures result == wsupply(Token, adm)
func TotalSupply() int64 {
	// @ unfold Tok(Token, adm)
	// @ after fold Tok(Token, adm)
	return Token.TotalSupply()
}

// @ requires Tok(Token, adm) // assumed at entry: Token left the realm (exported variable, handed to grc20reg.Register); only grc20's own methods can write it (borrow rule #2) and each keeps Tok; a type invariant checks this from T105
// @ ensures  Tok(Token, adm)
// @ ensures result == wbal(Token, adm, owner)
func BalanceOf(owner address) int64 {
	// @ unfold Tok(Token, adm)
	// @ after fold Tok(Token, adm)
	return Token.BalanceOf(owner)
}

// @ requires Tok(Token, adm) // assumed at entry: Token left the realm (exported variable, handed to grc20reg.Register); only grc20's own methods can write it (borrow rule #2) and each keeps Tok; a type invariant checks this from T105
// @ ensures  Tok(Token, adm)
func Allowance(owner, spender address) int64 {
	// @ unfold Tok(Token, adm)
	// @ after fold Tok(Token, adm)
	return Token.Allowance(owner, spender)
}

// @ requires Tok(Token, adm) // assumed at entry: Token left the realm (exported variable, handed to grc20reg.Register); only grc20's own methods can write it (borrow rule #2) and each keeps Tok; a type invariant checks this from T105
// @ requires amount >= 0
func Transfer(cur realm, to address, amount int64) {
	userTeller := adm.CallerTeller()
	checkErr(userTeller.Transfer(0, cur, to, amount))
}

// @ requires Tok(Token, adm) // assumed at entry: Token left the realm (exported variable, handed to grc20reg.Register); only grc20's own methods can write it (borrow rule #2) and each keeps Tok; a type invariant checks this from T105
// @ requires amount >= 0
func Approve(cur realm, spender address, amount int64) {
	userTeller := adm.CallerTeller()
	checkErr(userTeller.Approve(0, cur, spender, amount))
}

// @ requires Tok(Token, adm) // assumed at entry: Token left the realm (exported variable, handed to grc20reg.Register); only grc20's own methods can write it (borrow rule #2) and each keeps Tok; a type invariant checks this from T105
// @ requires amount >= 0
func TransferFrom(cur realm, from, to address, amount int64) {
	userTeller := adm.CallerTeller()
	checkErr(userTeller.TransferFrom(0, cur, from, to, amount))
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
