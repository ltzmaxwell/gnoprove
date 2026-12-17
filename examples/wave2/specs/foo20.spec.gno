package foo20

// @ use "grc20/ledger"
// @ use "grc20/reg"
// @ use "ownable/owner"
// @ use "ownable/assert"
// @ use "std/realm"
// @ use "std/slicesplit"
// @ use "std/strings"

// @ invariant privateLedger != nil ==> acc(Ledger(privateLedger))

// @ requires privateLedger == nil
// @ requires Ownable != nil && acc(Owned(Ownable), 1/2)
// @ ensures  acc(Owned(Ownable), 1/2)
// @ ensures  Token != nil && userTeller != nil && knownTeller(userTeller)
// @ ensures  acc(Token.id, wildcard) && acc(Token.name, wildcard) && acc(Token.symbol, wildcard)
// @ ensures  acc(Token.decimals, wildcard) && acc(Token.ledger, wildcard) && acc(Token.origRealm, wildcard)
// @ ensures  Token.ledger == privateLedger
func init(cur realm)

// @ requires userTeller != nil && knownTeller(userTeller)
// @ ensures  result >= 0
func TotalSupply() int64

// @ requires userTeller != nil && knownTeller(userTeller)
// @ ensures  result >= 0
func BalanceOf(owner address) int64

// @ requires userTeller != nil && knownTeller(userTeller)
// @ ensures  result >= 0
func Allowance(owner, spender address) int64

// @ requires userTeller != nil
// @ ensures  true
func Transfer(cur realm, to address, amount int64)

// @ requires userTeller != nil
// @ ensures  true
func Approve(cur realm, spender address, amount int64)

// @ requires userTeller != nil
// @ ensures  true
func TransferFrom(cur realm, from, to address, amount int64)

// @ requires privateLedger != nil
// @ ensures  true
func Faucet(cur realm)

// @ requires Ownable != nil && acc(Owned(Ownable), 1/2) && privateLedger != nil
// @ ensures  acc(Owned(Ownable), 1/2)
// @ ensures  old(callerOf(cur) == ownerOf(Ownable))
func Mint(cur realm, to address, amount int64)

// @ requires Ownable != nil && acc(Owned(Ownable), 1/2) && privateLedger != nil
// @ ensures  acc(Owned(Ownable), 1/2)
// @ ensures  old(callerOf(cur) == ownerOf(Ownable))
func Burn(cur realm, from address, amount int64)

// @ requires Token != nil && userTeller != nil && privateLedger != nil
// @ requires acc(Token.id, wildcard) && acc(Token.name, wildcard) && acc(Token.symbol, wildcard)
// @ requires acc(Token.decimals, wildcard) && acc(Token.ledger, wildcard) && acc(Token.origRealm, wildcard)
// @ requires Token.ledger == privateLedger
// @ ensures  len(result) >= 0
func Render(path string) string

// @ ensures err == nil
func checkErr(err error)
