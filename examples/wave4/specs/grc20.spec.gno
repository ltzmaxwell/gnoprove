package grc20

// @ use "avl/ledger"
// @ use "chain/subpath"
// @ use "seqid/seqid"
// @ use "std/address"
// @ use "std/overflow"
// @ use "std/realm"
// @ use "std/strconv"

/*@
contract AccountFn(n int, rlm realm) address
  requires true
  ensures true
@*/

type fnTeller struct {
	// @ slot AccountFn
	accountFn func(int, realm) address
}

// Conservation: total supply equals the sum of all balances, and every balance
// lies in [0, totalSupply]. NewToken establishes it; every function that
// writes a ledger, tellers included, requires it and ensures it again. It is
// not a type invariant: a ledger is also reached through Token and Teller.

// @ ensures result != nil && result2 != nil
// @ ensures acc(result.id) && acc(result.name) && acc(result.symbol) && acc(result.decimals) && acc(result.ledger) && acc(result.origRealm)
// @ ensures acc(result2.token) && result2.token == result
// @ ensures result.ledger == result2 && result.name == name && result.symbol == symbol && result.decimals == decimals
// @ ensures decimals >= 0 && decimals <= MaxDecimals
// @ ensures  owns(result2.totalSupply) && owns(result2.balances) && owns(Tree(result2.balances)) && owns(result2.allowances) && owns(Tree(result2.allowances))
// @ ensures  result2.totalSupply == 0 && total(result2.balances) == 0
// @ ensures  result2.totalSupply == total(result2.balances)
// @ ensures  forall k string :: {bal(result2.balances, k)} bal(result2.balances, k) <= result2.totalSupply
// @ ensures  forall k string :: {bal(result2.balances, k)} bal(result2.balances, k) >= 0
func NewToken(name, symbol string, decimals int, id seqid.ID, rlm realm) (*Token, *PrivateLedger)

// @ ensures result ==> (name != "" && len(name) <= MaxNameLen)
func validName(name string) bool

// @ ensures result ==> (s != "" && len(s) <= MaxSymbolLen)
func validSymbol(s string) bool

// @ ensures true
func isAlnum(c rune) bool

// @ ensures result == tok.name
func (tok Token) GetName() string

// @ ensures result == tok.symbol
func (tok Token) GetSymbol() string

// @ ensures result == tok.decimals
func (tok Token) GetDecimals() int

// @ requires tok.ledger != nil && acc(tok.ledger.totalSupply, 1/4)
// @ ensures  acc(tok.ledger.totalSupply, 1/4) && result == tok.ledger.totalSupply
func (tok Token) TotalSupply() int64

// @ requires tok.ledger != nil && acc(tok.ledger.balances, 1/4) && acc(Tree(tok.ledger.balances), 1/4)
// @ ensures  acc(tok.ledger.balances, 1/4) && acc(Tree(tok.ledger.balances), 1/4)
func (tok Token) KnownAccounts() int

// @ requires tok != nil && acc(tok.id, 1/4)
// @ ensures  acc(tok.id, 1/4) && result == tok.id
func (tok *Token) ID() string

// @ requires tok.ledger != nil && acc(tok.ledger.totalSupply, 1/4) && acc(tok.ledger.balances, 1/4) && acc(tok.ledger.allowances, 1/4) && acc(tok.ledger.token, 1/4) && acc(Tree(tok.ledger.balances), 1/4)
// @ ensures  acc(tok.ledger.totalSupply, 1/4) && acc(tok.ledger.balances, 1/4) && acc(tok.ledger.allowances, 1/4) && acc(tok.ledger.token, 1/4) && acc(Tree(tok.ledger.balances), 1/4)
func (tok Token) HasAddr(addr address) bool

// @ requires tok.ledger != nil && acc(tok.ledger.totalSupply, 1/4) && acc(tok.ledger.balances, 1/4) && acc(tok.ledger.allowances, 1/4) && acc(tok.ledger.token, 1/4) && acc(Tree(tok.ledger.balances), 1/4)
// @ ensures  acc(tok.ledger.totalSupply, 1/4) && acc(tok.ledger.balances, 1/4) && acc(tok.ledger.allowances, 1/4) && acc(tok.ledger.token, 1/4) && acc(Tree(tok.ledger.balances), 1/4)
// @ ensures  result == balance(tok.ledger.balances, addr)
func (tok Token) BalanceOf(addr address) int64

// @ requires tok.ledger != nil && acc(tok.ledger.totalSupply, 1/4) && acc(tok.ledger.balances, 1/4) && acc(tok.ledger.allowances, 1/4) && acc(tok.ledger.token, 1/4) && acc(Tree(tok.ledger.allowances), 1/4)
// @ ensures  acc(tok.ledger.totalSupply, 1/4) && acc(tok.ledger.balances, 1/4) && acc(tok.ledger.allowances, 1/4) && acc(tok.ledger.token, 1/4) && acc(Tree(tok.ledger.allowances), 1/4)
// @ ensures  result == balance(tok.ledger.allowances, allowanceKey(owner, spender))
func (tok Token) Allowance(owner, spender address) int64

// @ requires tok.ledger != nil && acc(tok.ledger.totalSupply, 1/4) && acc(tok.ledger.balances, 1/4) && acc(Tree(tok.ledger.balances), 1/4)
// @ ensures  acc(tok.ledger.totalSupply, 1/4) && acc(tok.ledger.balances, 1/4) && acc(Tree(tok.ledger.balances), 1/4)
// @ ensures  len(result) >= 0
func (tok Token) RenderHome() string

// @ requires led != nil && reads(led.totalSupply, 1/4) && reads(led.balances, 1/4) && reads(Tree(led.balances), 1/4)
// @ requires reads(led.allowances, 1/4) && owns(Tree(led.allowances)) && reads(led.token, 1/4)
// @ requires led.totalSupply == total(led.balances)
// @ requires forall k string :: {bal(led.balances, k)} bal(led.balances, k) <= led.totalSupply
// @ requires forall k string :: {bal(led.balances, k)} bal(led.balances, k) >= 0
// @ ensures  led != nil && reads(led.totalSupply, 1/4) && reads(led.balances, 1/4) && reads(Tree(led.balances), 1/4)
// @ ensures  reads(led.allowances, 1/4) && owns(Tree(led.allowances)) && reads(led.token, 1/4)
// @ ensures  result == nil ==> amount >= 0 && old(balance(led.allowances, allowanceKey(owner, spender))) >= amount && balance(led.allowances, allowanceKey(owner, spender)) == old(balance(led.allowances, allowanceKey(owner, spender))) - amount
// @ ensures  result != nil ==> unchanged(balance(led.allowances, allowanceKey(owner, spender)))
// @ ensures  for each k, b in led.allowances where k != allowanceKey(owner, spender): b == old(b)
// @ ensures  led.totalSupply == total(led.balances)
// @ ensures  forall k string :: {bal(led.balances, k)} bal(led.balances, k) <= led.totalSupply
// @ ensures  forall k string :: {bal(led.balances, k)} bal(led.balances, k) >= 0
func (led *PrivateLedger) SpendAllowance(owner, spender address, amount int64) error

// @ requires led != nil && reads(led.totalSupply, 1/2) && reads(led.balances, 1/2) && owns(Tree(led.balances))
// @ requires reads(led.allowances, 1/4) && reads(led.token, 1/4) && led.token != nil && reads(led.token.id, 1/4)
// @ requires led.totalSupply == total(led.balances)
// @ requires forall k string :: {bal(led.balances, k)} bal(led.balances, k) <= led.totalSupply
// @ requires forall k string :: {bal(led.balances, k)} bal(led.balances, k) >= 0
// @ ensures  led != nil && reads(led.totalSupply, 1/2) && reads(led.balances, 1/2) && owns(Tree(led.balances))
// @ ensures  reads(led.allowances, 1/4) && reads(led.token, 1/4) && reads(led.token.id, 1/4)
// @ ensures  unchanged(led.totalSupply)
// @ ensures  from.IsValid() && to.IsValid() && from != to && amount >= 0 && old(balance(led.balances, from)) >= amount ==> result == nil
// @ ensures  result == nil ==> amount >= 0 && old(balance(led.balances, from)) >= amount && balance(led.balances, from) == old(balance(led.balances, from)) - amount && balance(led.balances, to) == old(balance(led.balances, to)) + amount
// @ ensures  result != nil ==> unchanged(balance(led.balances, from), balance(led.balances, to))
// @ ensures  for each k, b in led.balances where k != from && k != to: b == old(b)
// @ ensures  total(led.balances) == old(total(led.balances))
// @ ensures  led.totalSupply == total(led.balances)
// @ ensures  forall k string :: {bal(led.balances, k)} bal(led.balances, k) <= led.totalSupply
// @ ensures  forall k string :: {bal(led.balances, k)} bal(led.balances, k) >= 0
func (led *PrivateLedger) Transfer(from, to address, amount int64) error

// @ requires led != nil && reads(led.totalSupply, 5/8) && reads(led.balances, 5/8) && owns(Tree(led.balances))
// @ requires reads(led.allowances, 3/8) && owns(Tree(led.allowances)) && reads(led.token, 3/8) && led.token != nil && reads(led.token.id, 1/4)
// @ requires led.totalSupply == total(led.balances)
// @ requires forall k string :: {bal(led.balances, k)} bal(led.balances, k) <= led.totalSupply
// @ requires forall k string :: {bal(led.balances, k)} bal(led.balances, k) >= 0
// @ ensures  led != nil && reads(led.totalSupply, 5/8) && reads(led.balances, 5/8) && owns(Tree(led.balances))
// @ ensures  reads(led.allowances, 3/8) && owns(Tree(led.allowances)) && reads(led.token, 3/8) && reads(led.token.id, 1/4)
// @ ensures  unchanged(led.totalSupply)
// @ ensures  total(led.balances) == old(total(led.balances))
// @ ensures  result == nil ==> amount >= 0 && old(balance(led.balances, owner)) >= amount && balance(led.balances, owner) == old(balance(led.balances, owner)) - amount && balance(led.balances, to) == old(balance(led.balances, to)) + amount
// @ ensures  result == nil ==> old(balance(led.allowances, allowanceKey(owner, spender))) >= amount && balance(led.allowances, allowanceKey(owner, spender)) == old(balance(led.allowances, allowanceKey(owner, spender))) - amount
// @ ensures  result != nil ==> unchanged(balance(led.balances, owner), balance(led.balances, to), balance(led.allowances, allowanceKey(owner, spender)))
// @ ensures  for each k, b in led.balances where k != owner && k != to: b == old(b)
// @ ensures  for each k, b in led.allowances where k != allowanceKey(owner, spender): b == old(b)
// @ ensures  led.totalSupply == total(led.balances)
// @ ensures  forall k string :: {bal(led.balances, k)} bal(led.balances, k) <= led.totalSupply
// @ ensures  forall k string :: {bal(led.balances, k)} bal(led.balances, k) >= 0
func (led *PrivateLedger) TransferFrom(owner, spender, to address, amount int64) error

// @ requires led != nil && reads(led.totalSupply, 1/4) && reads(led.balances, 1/4) && reads(Tree(led.balances), 1/4)
// @ requires reads(led.allowances, 1/2) && owns(Tree(led.allowances)) && reads(led.token, 1/4) && led.token != nil && reads(led.token.id, 1/4)
// @ requires led.totalSupply == total(led.balances)
// @ requires forall k string :: {bal(led.balances, k)} bal(led.balances, k) <= led.totalSupply
// @ requires forall k string :: {bal(led.balances, k)} bal(led.balances, k) >= 0
// @ ensures  led != nil && reads(led.totalSupply, 1/4) && reads(led.balances, 1/4) && reads(Tree(led.balances), 1/4)
// @ ensures  reads(led.allowances, 1/2) && owns(Tree(led.allowances)) && reads(led.token, 1/4) && reads(led.token.id, 1/4)
// @ ensures  result == nil ==> amount >= 0 && balance(led.allowances, allowanceKey(owner, spender)) == amount
// @ ensures  result != nil ==> unchanged(balance(led.allowances, allowanceKey(owner, spender)))
// @ ensures  for each k, b in led.allowances where k != allowanceKey(owner, spender): b == old(b)
// @ ensures  led.totalSupply == total(led.balances)
// @ ensures  forall k string :: {bal(led.balances, k)} bal(led.balances, k) <= led.totalSupply
// @ ensures  forall k string :: {bal(led.balances, k)} bal(led.balances, k) >= 0
func (led *PrivateLedger) Approve(owner, spender address, amount int64) error

// @ requires led != nil && owns(led.totalSupply) && reads(led.balances, 1/2) && owns(Tree(led.balances))
// @ requires reads(led.allowances, 1/4) && reads(led.token, 1/4) && led.token != nil && reads(led.token.id, 1/4)
// @ requires led.totalSupply == total(led.balances)
// @ requires forall k string :: {bal(led.balances, k)} bal(led.balances, k) <= led.totalSupply
// @ requires forall k string :: {bal(led.balances, k)} bal(led.balances, k) >= 0
// @ ensures  led != nil && owns(led.totalSupply) && reads(led.balances, 1/2) && owns(Tree(led.balances))
// @ ensures  reads(led.allowances, 1/4) && reads(led.token, 1/4) && reads(led.token.id, 1/4)
// @ ensures  result == nil ==> amount >= 0 && balance(led.balances, addr) == old(balance(led.balances, addr)) + amount && led.totalSupply == old(led.totalSupply) + amount
// @ ensures  result != nil ==> unchanged(led.totalSupply, balance(led.balances, addr))
// @ ensures  for each k, b in led.balances where k != addr: b == old(b)
// @ ensures  led.totalSupply == total(led.balances)
// @ ensures  forall k string :: {bal(led.balances, k)} bal(led.balances, k) <= led.totalSupply
// @ ensures  forall k string :: {bal(led.balances, k)} bal(led.balances, k) >= 0
func (led *PrivateLedger) Mint(addr address, amount int64) error

// @ requires led != nil && owns(led.totalSupply) && reads(led.balances, 1/2) && owns(Tree(led.balances))
// @ requires reads(led.allowances, 1/4) && reads(led.token, 1/4) && led.token != nil && reads(led.token.id, 1/4)
// @ requires led.totalSupply == total(led.balances)
// @ requires forall k string :: {bal(led.balances, k)} bal(led.balances, k) <= led.totalSupply
// @ requires forall k string :: {bal(led.balances, k)} bal(led.balances, k) >= 0
// @ ensures  led != nil && owns(led.totalSupply) && reads(led.balances, 1/2) && owns(Tree(led.balances))
// @ ensures  reads(led.allowances, 1/4) && reads(led.token, 1/4) && reads(led.token.id, 1/4)
// @ ensures  result == nil ==> amount >= 0 && old(balance(led.balances, addr)) >= amount && balance(led.balances, addr) == old(balance(led.balances, addr)) - amount && led.totalSupply == old(led.totalSupply) - amount
// @ ensures  result != nil ==> unchanged(led.totalSupply, balance(led.balances, addr))
// @ ensures  for each k, b in led.balances where k != addr: b == old(b)
// @ ensures  led.totalSupply == total(led.balances)
// @ ensures  forall k string :: {bal(led.balances, k)} bal(led.balances, k) <= led.totalSupply
// @ ensures  forall k string :: {bal(led.balances, k)} bal(led.balances, k) >= 0
func (led *PrivateLedger) Burn(addr address, amount int64) error

// @ requires reads(Tree(led.balances), 1/4)
// @ ensures  reads(Tree(led.balances), 1/4)
func (led PrivateLedger) hasAddr(addr address) bool

// @ requires reads(Tree(led.balances), 1/4)
// @ ensures  reads(Tree(led.balances), 1/4)
// @ ensures  result == balance(led.balances, addr)
func (led PrivateLedger) balanceOf(addr address) int64

// @ requires reads(Tree(led.allowances), 1/4)
// @ ensures  reads(Tree(led.allowances), 1/4)
// @ ensures  result == balance(led.allowances, allowanceKey(owner, spender))
func (led PrivateLedger) allowance(owner, spender address) int64

// @ pure
func allowanceKey(owner, spender address) string

// @ requires ledger != nil ==> acc(ledger.token, 1/4)
// @ ensures  ledger != nil && acc(ledger.token, 1/4) && result != nil
func (ledger *PrivateLedger) CallerTeller() Teller

// @ ensures tok != nil && result != nil
func (tok *Token) ReadonlyTeller() Teller

// @ ensures tok != nil && result != nil
func (tok *Token) RealmTeller(_ int, rlm realm) Teller

// @ ensures tok != nil && result != nil
func (tok *Token) RealmSubTeller(_ int, rlm realm, slug string) Teller

// @ requires ledger != nil ==> acc(ledger.token, 1/4)
// @ ensures  ledger != nil && acc(ledger.token, 1/4) && result != nil
func (ledger *PrivateLedger) ImpersonateTeller(addr address) Teller

// @ requires ft != nil && acc(ft.homeGuard, 1/4) && (ft.homeGuard ==> (acc(ft.Token, 1/4) && ft.Token != nil && acc(ft.Token.origRealm, 1/4)))
// @ ensures  acc(ft.homeGuard, 1/4) && (ft.homeGuard ==> (acc(ft.Token, 1/4) && ft.Token != nil && acc(ft.Token.origRealm, 1/4)))
// @ ensures  !ft.homeGuard ==> result == nil
// @ ensures  result == nil && ft.homeGuard ==> rlm.PkgPath() == ft.Token.origRealm || (exists s string :: rlm.PkgPath() == ft.Token.origRealm + "#" + s)
func (ft *fnTeller) guardHome(_ int, rlm realm) error

// @ requires ft != nil && acc(ft.accountFn, 1/4) && acc(ft.homeGuard, 1/2) && acc(ft.Token, 1/2)
// @ requires ft.Token != nil && acc(ft.Token.origRealm, 1/2) && acc(ft.Token.id, 1/2) && acc(ft.Token.ledger, 1/2) && ft.Token.ledger != nil
// @ requires acc(ft.Token.ledger.totalSupply, 3/4) && acc(ft.Token.ledger.balances, 3/4) && acc(Tree(ft.Token.ledger.balances))
// @ requires ft.Token.ledger.totalSupply == total(ft.Token.ledger.balances)
// @ requires forall k string :: {bal(ft.Token.ledger.balances, k)} bal(ft.Token.ledger.balances, k) <= ft.Token.ledger.totalSupply
// @ requires forall k string :: {bal(ft.Token.ledger.balances, k)} bal(ft.Token.ledger.balances, k) >= 0
// @ requires acc(ft.Token.ledger.allowances, 3/4) && acc(Tree(ft.Token.ledger.allowances), 1/2) && acc(ft.Token.ledger.token, 3/4) && ft.Token.ledger.token == ft.Token
// @ ensures  acc(ft.accountFn, 1/4) && acc(ft.homeGuard, 1/2) && acc(ft.Token, 1/2)
// @ ensures  acc(ft.Token.origRealm, 1/2) && acc(ft.Token.id, 1/2) && acc(ft.Token.ledger, 1/2)
// @ ensures  acc(ft.Token.ledger.totalSupply, 3/4) && acc(ft.Token.ledger.balances, 3/4) && acc(Tree(ft.Token.ledger.balances))
// @ ensures  acc(ft.Token.ledger.allowances, 3/4) && acc(Tree(ft.Token.ledger.allowances), 1/2) && acc(ft.Token.ledger.token, 3/4)
// @ ensures  ft.Token.ledger.totalSupply == total(ft.Token.ledger.balances)
// @ ensures  forall k string :: {bal(ft.Token.ledger.balances, k)} bal(ft.Token.ledger.balances, k) <= ft.Token.ledger.totalSupply
// @ ensures  forall k string :: {bal(ft.Token.ledger.balances, k)} bal(ft.Token.ledger.balances, k) >= 0
func (ft *fnTeller) Transfer(_ int, rlm realm, to address, amount int64) error

// @ requires ft != nil && acc(ft.accountFn, 1/4) && acc(ft.homeGuard, 1/2) && acc(ft.Token, 1/2)
// @ requires ft.Token != nil && acc(ft.Token.origRealm, 1/2) && acc(ft.Token.id, 1/2) && acc(ft.Token.ledger, 1/2) && ft.Token.ledger != nil
// @ requires acc(ft.Token.ledger.totalSupply, 3/4) && acc(ft.Token.ledger.balances, 3/4) && acc(Tree(ft.Token.ledger.balances), 1/2)
// @ requires ft.Token.ledger.totalSupply == total(ft.Token.ledger.balances)
// @ requires forall k string :: {bal(ft.Token.ledger.balances, k)} bal(ft.Token.ledger.balances, k) <= ft.Token.ledger.totalSupply
// @ requires forall k string :: {bal(ft.Token.ledger.balances, k)} bal(ft.Token.ledger.balances, k) >= 0
// @ requires acc(ft.Token.ledger.allowances, 3/4) && acc(Tree(ft.Token.ledger.allowances))
// @ requires acc(ft.Token.ledger.token, 3/4) && ft.Token.ledger.token == ft.Token
// @ ensures  acc(ft.accountFn, 1/4) && acc(ft.homeGuard, 1/2) && acc(ft.Token, 1/2)
// @ ensures  acc(ft.Token.origRealm, 1/2) && acc(ft.Token.id, 1/2) && acc(ft.Token.ledger, 1/2)
// @ ensures  acc(ft.Token.ledger.totalSupply, 3/4) && acc(ft.Token.ledger.balances, 3/4) && acc(Tree(ft.Token.ledger.balances), 1/2)
// @ ensures  acc(ft.Token.ledger.allowances, 3/4) && acc(Tree(ft.Token.ledger.allowances)) && acc(ft.Token.ledger.token, 3/4)
// @ ensures  ft.Token.ledger.totalSupply == total(ft.Token.ledger.balances)
// @ ensures  forall k string :: {bal(ft.Token.ledger.balances, k)} bal(ft.Token.ledger.balances, k) <= ft.Token.ledger.totalSupply
// @ ensures  forall k string :: {bal(ft.Token.ledger.balances, k)} bal(ft.Token.ledger.balances, k) >= 0
func (ft *fnTeller) Approve(_ int, rlm realm, spender address, amount int64) error

// @ requires ft != nil && acc(ft.accountFn, 1/4) && acc(ft.homeGuard, 1/2) && acc(ft.Token, 1/2)
// @ requires ft.Token != nil && acc(ft.Token.origRealm, 1/2) && acc(ft.Token.id, 1/2) && acc(ft.Token.ledger, 1/2) && ft.Token.ledger != nil
// @ requires acc(ft.Token.ledger.totalSupply, 3/4) && acc(ft.Token.ledger.balances, 3/4) && acc(Tree(ft.Token.ledger.balances))
// @ requires ft.Token.ledger.totalSupply == total(ft.Token.ledger.balances)
// @ requires forall k string :: {bal(ft.Token.ledger.balances, k)} bal(ft.Token.ledger.balances, k) <= ft.Token.ledger.totalSupply
// @ requires forall k string :: {bal(ft.Token.ledger.balances, k)} bal(ft.Token.ledger.balances, k) >= 0
// @ requires acc(ft.Token.ledger.allowances, 7/8) && acc(Tree(ft.Token.ledger.allowances))
// @ requires acc(ft.Token.ledger.token, 7/8) && ft.Token.ledger.token == ft.Token
// @ ensures  acc(ft.accountFn, 1/4) && acc(ft.homeGuard, 1/2) && acc(ft.Token, 1/2)
// @ ensures  acc(ft.Token.origRealm, 1/2) && acc(ft.Token.id, 1/2) && acc(ft.Token.ledger, 1/2)
// @ ensures  acc(ft.Token.ledger.totalSupply, 3/4) && acc(ft.Token.ledger.balances, 3/4) && acc(Tree(ft.Token.ledger.balances))
// @ ensures  acc(ft.Token.ledger.allowances, 7/8) && acc(Tree(ft.Token.ledger.allowances)) && acc(ft.Token.ledger.token, 7/8)
// @ ensures  ft.Token.ledger.totalSupply == total(ft.Token.ledger.balances)
// @ ensures  forall k string :: {bal(ft.Token.ledger.balances, k)} bal(ft.Token.ledger.balances, k) <= ft.Token.ledger.totalSupply
// @ ensures  forall k string :: {bal(ft.Token.ledger.balances, k)} bal(ft.Token.ledger.balances, k) >= 0
func (ft *fnTeller) TransferFrom(_ int, rlm realm, owner, to address, amount int64) error

// @ ensures slug == "" ==> result == addr
func accountSlugAddr(addr address, slug string) address

// @ ensures true
func IsCanonicalTeller(t Teller) bool
