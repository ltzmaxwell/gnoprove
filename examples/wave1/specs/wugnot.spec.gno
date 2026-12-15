package wugnot

// @ use "grc20/ledger"
// @ use "grc20/reg"
// @ use "chain/banker"
// @ use "std/realm"
// @ use "chain/runtime"
// @ use "std/slicesplit"
// @ use "std/strings"

// @ ensures Token != nil && acc(Ledger(adm)) && gsupply(adm) == 0
// @ ensures acc(Token.id, wildcard) && acc(Token.name, wildcard) && acc(Token.symbol, wildcard)
// @ ensures acc(Token.decimals, wildcard) && acc(Token.ledger, wildcard) && acc(Token.origRealm, wildcard)
// @ ensures Token.ledger == adm
func init(cur realm)

// @ requires Token != nil && acc(Ledger(adm))
// @ requires acc(Token.id, wildcard) && acc(Token.name, wildcard) && acc(Token.symbol, wildcard)
// @ requires acc(Token.decimals, wildcard) && acc(Token.ledger, wildcard) && acc(Token.origRealm, wildcard)
// @ requires Token.ledger == adm
// @ ensures  acc(Ledger(adm))
// @ ensures  gsupply(adm) - old(gsupply(adm)) >= ugnotMinDeposit
// @ ensures  gsupply(adm) - old(gsupply(adm)) == sentUgnot()
// @ ensures  gbal(adm, callerOf(cur)) - old(gbal(adm, callerOf(cur))) == sentUgnot()
func Deposit(cur realm)

// @ requires acc(Bank()) && Token != nil && acc(Ledger(adm))
// @ requires acc(Token.id, wildcard) && acc(Token.name, wildcard) && acc(Token.symbol, wildcard)
// @ requires acc(Token.decimals, wildcard) && acc(Token.ledger, wildcard) && acc(Token.origRealm, wildcard)
// @ requires Token.ledger == adm
// @ requires gbal(adm, callerOf(cur)) <= ugnot(cur.Address())
// @ ensures  acc(Bank()) && acc(Ledger(adm))
// @ ensures  amount >= wugnotMinDeposit
// @ ensures  amount <= old(gbal(adm, callerOf(cur)))
// @ ensures  gbal(adm, callerOf(cur)) == old(gbal(adm, callerOf(cur))) - amount
// @ ensures  gsupply(adm) == old(gsupply(adm)) - amount
// @ ensures  callerOf(cur) != cur.Address() ==> ugnot(cur.Address()) == old(ugnot(cur.Address())) - amount
// @ ensures  callerOf(cur) != cur.Address() ==> ugnot(callerOf(cur)) == old(ugnot(callerOf(cur))) + amount
// @ ensures  callerOf(cur) != cur.Address() ==> ugnot(cur.Address()) - gsupply(adm) == old(ugnot(cur.Address())) - old(gsupply(adm))
// @ ensures  forall a address :: {ugnot(a)} a != cur.Address() && a != callerOf(cur) ==> ugnot(a) == old(ugnot(a))
func Withdraw(cur realm, amount int64)

// @ requires Token != nil && acc(Ledger(adm), 1/2)
// @ requires acc(Token.id, wildcard) && acc(Token.name, wildcard) && acc(Token.symbol, wildcard)
// @ requires acc(Token.decimals, wildcard) && acc(Token.ledger, wildcard) && acc(Token.origRealm, wildcard)
// @ requires Token.ledger == adm
// @ ensures  acc(Ledger(adm), 1/2)
// @ ensures  result == gsupply(adm)
func TotalSupply() int64

// @ requires Token != nil && acc(Ledger(adm), 1/2)
// @ requires acc(Token.id, wildcard) && acc(Token.name, wildcard) && acc(Token.symbol, wildcard)
// @ requires acc(Token.decimals, wildcard) && acc(Token.ledger, wildcard) && acc(Token.origRealm, wildcard)
// @ requires Token.ledger == adm
// @ ensures  acc(Ledger(adm), 1/2)
// @ ensures  result == gbal(adm, owner)
func BalanceOf(owner address) int64

// @ requires Token != nil && acc(Ledger(adm), 1/2)
// @ requires acc(Token.id, wildcard) && acc(Token.name, wildcard) && acc(Token.symbol, wildcard)
// @ requires acc(Token.decimals, wildcard) && acc(Token.ledger, wildcard) && acc(Token.origRealm, wildcard)
// @ requires Token.ledger == adm
// @ ensures  acc(Ledger(adm), 1/2) && result >= 0
func Allowance(owner, spender address) int64

// @ requires Token != nil && acc(Ledger(adm), 1/2)
// @ requires acc(Token.id, wildcard) && acc(Token.name, wildcard) && acc(Token.symbol, wildcard)
// @ requires acc(Token.decimals, wildcard) && acc(Token.ledger, wildcard) && acc(Token.origRealm, wildcard)
// @ requires Token.ledger == adm
// @ ensures  acc(Ledger(adm), 1/2)
func Render(path string) string

// @ ensures true
func Transfer(cur realm, to address, amount int64)

// @ ensures true
func Approve(cur realm, spender address, amount int64)

// @ ensures true
func TransferFrom(cur realm, from, to address, amount int64)

// @ ensures condition
func require(condition bool, msg string)

// @ ensures err == nil
func checkErr(err error)
