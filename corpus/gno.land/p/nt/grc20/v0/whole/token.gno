package grc20
// @ use "avl/ledger"
// @ use "std/overflow"

import (
	"chain"
	"math"
	"math/overflow"
	"strconv"

	"gno.land/p/nt/seqid/v0"
	"gno.land/p/nt/ufmt/v0"
)

// NewToken creates a Token whose origRealm is bound to the calling realm.
// rlm must be the caller's own captured cur (asserted via rlm.IsCurrent()),
// and rlm.PkgPath() — the calling realm itself — becomes the Token's
// origRealm. Token.ID() returns origRealm + "." + symbol + "." + id.
//
// Because IsCurrent runtime-validates that rlm came from the live
// crossing frame, origRealm is unforgeable: an external realm cannot
// fabricate a Token claiming to belong to a different package.
//
// Realms that create multiple tokens should allocate id from one persistent
// seqid.ID, shared by every creation path, to avoid conflicting identifiers:
//
//	var nextTokenID seqid.ID
//	Token, ledger := grc20.NewToken("Foo", "FOO", 4, nextTokenID.Next(), cur)
//
// A realm that creates only a single token can pass 0 directly, since no
// other token of that realm can collide with it.
//
// If the Token should be discoverable, follow up with
// grc20reg.Register(cross(cur), Token, slug). The registry key is Token.ID().
//
// Every successful call emits a NewToken event carrying the resulting
// Token.ID(). Because Token's fields are unexported, NewToken is the only way a
// Token can come into existence, so this event makes token creation fully
// observable: an indexer that sees the same Token.ID() announced twice knows the
// realm built two independent ledgers behind one identifier, and that every
// later Mint/Burn/Transfer/Approval carrying that id is ambiguous. Such a realm
// is emitting untrustworthy events and should be flagged or ignored wholesale.
func NewToken(name, symbol string, decimals int, id seqid.ID, rlm realm) (*Token, *PrivateLedger) {
	if !rlm.IsCurrent() {
		panic(ErrSpoofedRealm)
	}
	pkgPath := rlm.PkgPath()
	if pkgPath == "" {
		panic(ErrNotRealm)
	}
	if !validName(name) {
		panic(ErrInvalidName)
	}
	if !validSymbol(symbol) {
		panic(ErrInvalidSymbol)
	}
	if decimals < 0 || decimals > MaxDecimals {
		panic(ErrInvalidDecimals)
	}
	// origRealm drops any realm.Sub subpath: a token created while its realm
	// operates under a sub identity still belongs to the host realm. guardHome
	// resolves the invoking host the same way, so storing the raw path here
	// would pin the token to that sub and lock its own realm out for good.
	origRealm, _, _ := chain.SplitPkgSubPath(pkgPath)
	ledger := &PrivateLedger{}
	token := &Token{
		id:        pkgPath + "." + symbol + "." + id.String(),
		name:      name,
		symbol:    symbol,
		decimals:  decimals,
		ledger:    ledger,
		origRealm: origRealm,
	}
	ledger.token = token

	chain.Emit(
		NewTokenEvent,
		"token", token.id,
		"name", name,
		"symbol", symbol,
		"decimals", strconv.Itoa(decimals),
	)

	return token, ledger
}

// validName reports whether name is a valid display name: non-empty,
// within MaxNameLen, and contains no control characters (any rune
// below 0x20 or 0x7f). Permits Unicode letters, digits, punctuation,
// and spaces — name is purely a display field.
// @ ensures result ==> name != "" && len(name) <= MaxNameLen
func validName(name string) bool {
	if name == "" || len(name) > MaxNameLen {
		return false
	}
	for _, c := range name {
		if c < 0x20 || c == 0x7f {
			return false
		}
	}
	return true
}

// validSymbol reports whether s is valid slug-compatible metadata: non-empty,
// within MaxSymbolLen, and consists only of [A-Za-z0-9_-].
// @ ensures result ==> s != "" && len(s) <= MaxSymbolLen
func validSymbol(s string) bool {
	if s == "" || len(s) > MaxSymbolLen {
		return false
	}
	for _, c := range s {
		if !isAlnum(c) && c != '_' && c != '-' {
			return false
		}
	}
	return true
}

// @ ensures result == ((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9'))
func isAlnum(c rune) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
}

// GetName returns the name of the token.
// @ ensures result == tok.name
func (tok Token) GetName() string { return tok.name }

// GetSymbol returns the symbol of the token.
// @ ensures result == tok.symbol
func (tok Token) GetSymbol() string { return tok.symbol }

// GetDecimals returns the number of decimals used to get the token's precision.
// @ ensures result == tok.decimals
func (tok Token) GetDecimals() int { return tok.decimals }

// TotalSupply returns the total supply of the token.
// @ requires reads(tok.ledger.totalSupply)
// @ ensures  reads(tok.ledger.totalSupply) && result == tok.ledger.totalSupply
func (tok Token) TotalSupply() int64 { return tok.ledger.totalSupply }

// KnownAccounts returns the number of known accounts in the bank.
// @ requires reads(tok.ledger.balances, 1/4) && reads(Tree(tok.ledger.balances))
// @ ensures  reads(tok.ledger.balances, 1/4) && reads(Tree(tok.ledger.balances))
func (tok Token) KnownAccounts() int { return tok.ledger.balances.Size() }

// ID returns the Identifier of the token.
// It is composed of the original realm, the symbol, and the provided id.
// @ ensures result == tok.id
func (tok *Token) ID() string {
	return tok.id
}

// HasAddr checks if the specified address is a known account in the bank.
// @ requires reads(tok.ledger.totalSupply) && reads(tok.ledger.balances) && reads(tok.ledger.allowances) &&
// @ reads(tok.ledger.token) && reads(Tree(tok.ledger.balances))
// @ ensures  reads(tok.ledger.totalSupply) && reads(tok.ledger.balances) && reads(tok.ledger.allowances) &&
// @ reads(tok.ledger.token) && reads(Tree(tok.ledger.balances))
func (tok Token) HasAddr(addr address) bool {
	return tok.ledger.hasAddr(addr)
}

// BalanceOf returns the balance of the specified address.
// @ requires reads(tok.ledger.totalSupply) && reads(tok.ledger.balances) && reads(tok.ledger.allowances) &&
// @ reads(tok.ledger.token) && reads(Tree(tok.ledger.balances))
// @ ensures  reads(tok.ledger.totalSupply) && reads(tok.ledger.balances) && reads(tok.ledger.allowances) &&
// @ reads(tok.ledger.token) && reads(Tree(tok.ledger.balances))
// @ ensures  result == balance(tok.ledger.balances, addr) && result >= 0
func (tok Token) BalanceOf(addr address) int64 {
	return tok.ledger.balanceOf(addr)
}

// Allowance returns the allowance of the specified owner and spender.
// @ requires reads(tok.ledger.totalSupply) && reads(tok.ledger.balances) && reads(tok.ledger.allowances) &&
// @ reads(tok.ledger.token) && reads(Tree(tok.ledger.allowances))
// @ ensures  reads(tok.ledger.totalSupply) && reads(tok.ledger.balances) && reads(tok.ledger.allowances) &&
// @ reads(tok.ledger.token) && reads(Tree(tok.ledger.allowances))
// @ ensures  result == balance(tok.ledger.allowances, allowanceKey(owner, spender)) && result >= 0
func (tok Token) Allowance(owner, spender address) int64 {
	return tok.ledger.allowance(owner, spender)
}

func (tok Token) RenderHome() string {
	str := ""
	str += ufmt.Sprintf("# %s ($%s)\n\n", tok.name, tok.symbol)
	str += ufmt.Sprintf("* **Decimals**: %d\n", tok.decimals)
	str += ufmt.Sprintf("* **Total supply**: %d\n", tok.ledger.totalSupply)
	str += ufmt.Sprintf("* **Known accounts**: %d\n", tok.KnownAccounts())
	return str
}

// SpendAllowance decreases the allowance of the specified owner and spender.
// @ requires reads(led.allowances, 1/8) && owns(Tree(led.allowances))
// @ ensures  reads(led.allowances, 1/8) && owns(Tree(led.allowances))
// @ ensures  result == nil ==> amount >= 0 &&
// @ old(balance(led.allowances, allowanceKey(owner, spender))) >= amount &&
// @ balance(led.allowances, allowanceKey(owner, spender)) == old(balance(led.allowances, allowanceKey(owner, spender))) - amount
// @ ensures  result != nil ==> unchanged(balance(led.allowances, allowanceKey(owner, spender)))
// @ ensures  for each k, b in led.allowances where k != allowanceKey(owner, spender): b == old(b)
func (led *PrivateLedger) SpendAllowance(owner, spender address, amount int64) error {
	if !owner.IsValid() || !spender.IsValid() {
		return ErrInvalidAddress
	}

	if amount < 0 {
		return ErrInvalidAmount
	}
	// do nothing
	if amount == 0 {
		return nil
	}

	currentAllowance := led.allowance(owner, spender)
	if currentAllowance < amount {
		return ErrInsufficientAllowance
	}

	key := allowanceKey(owner, spender)
	newAllowance := overflow.Sub64p(currentAllowance, amount)

	if newAllowance == 0 {
		led.allowances.Remove(key)
	} else {
		led.allowances.Set(key, newAllowance)
	}

	return nil
}

// Transfer transfers tokens from the specified from address to the specified to address.
// @ requires reads(led.allowances, 1/4)
// @ ensures  reads(led.allowances, 1/4)
// @ ensures  unchanged(led.totalSupply)
// @ ensures  from.IsValid() && to.IsValid() && from != to && amount >= 0 &&
// @ old(balance(led.balances, from)) >= amount ==> result == nil
// @ ensures  result == nil ==> amount >= 0 && old(balance(led.balances, from)) >= amount &&
// @ balance(led.balances, from) == old(balance(led.balances, from)) - amount &&
// @ balance(led.balances, to) == old(balance(led.balances, to)) + amount
// @ ensures  result != nil ==> unchanged(balance(led.balances, from), balance(led.balances, to))
// @ ensures  for each k, b in led.balances where k != from && k != to: b == old(b)
// @ ensures  total(led.balances) == old(total(led.balances))
func (led *PrivateLedger) Transfer(from, to address, amount int64) error {
	if !from.IsValid() {
		return ErrInvalidAddress
	}
	if !to.IsValid() {
		return ErrInvalidAddress
	}
	if from == to {
		return ErrCannotTransferToSelf
	}
	if amount < 0 {
		return ErrInvalidAmount
	}

	var (
		toBalance   = led.balanceOf(to)
		fromBalance = led.balanceOf(from)
	)

	if fromBalance < amount {
		return ErrInsufficientBalance
	}

	var (
		newToBalance   = overflow.Add64p(toBalance, amount)
		newFromBalance = overflow.Sub64p(fromBalance, amount)
	)

	led.balances.Set(string(to), newToBalance)

	if newFromBalance == 0 {
		led.balances.Remove(string(from))
	} else {
		led.balances.Set(string(from), newFromBalance)
	}

	chain.Emit(
		TransferEvent,
		"token", led.token.ID(),
		"from", from.String(),
		"to", to.String(),
		"value", strconv.Itoa(int(amount)),
	)

	return nil
}

// TransferFrom transfers tokens from the specified owner to the specified to address.
// It first checks if the owner has sufficient balance and then decreases the allowance.
// @ requires reads(led.allowances) && owns(Tree(led.allowances))
// @ ensures  reads(led.allowances) && owns(Tree(led.allowances))
func (led *PrivateLedger) TransferFrom(owner, spender, to address, amount int64) error {
	if amount < 0 {
		return ErrInvalidAmount
	}

	if !owner.IsValid() || !to.IsValid() {
		return ErrInvalidAddress
	}

	if owner == to {
		return ErrCannotTransferToSelf
	}

	if led.balanceOf(owner) < amount {
		return ErrInsufficientBalance
	}

	// The check above guarantees that Transfer will succeed, ensuring
	// atomicity for the subsequent operations.
	if err := led.SpendAllowance(owner, spender, amount); err != nil {
		return err
	}

	// @ assert owner.IsValid() && to.IsValid() && owner != to && amount >= 0
	// @ assert balance(led.balances, owner) >= amount
	if err := led.Transfer(owner, to, amount); err != nil {
		return err
	}

	return nil
}

// Approve sets the allowance of the specified owner and spender.
// @ requires reads(led.allowances, 1/8) && owns(Tree(led.allowances))
// @ ensures  reads(led.allowances, 1/8) && owns(Tree(led.allowances))
// @ ensures  result == nil ==> amount >= 0 && balance(led.allowances, allowanceKey(owner, spender)) == amount
// @ ensures  result != nil ==> unchanged(balance(led.allowances, allowanceKey(owner, spender)))
// @ ensures  for each k, b in led.allowances where k != allowanceKey(owner, spender): b == old(b)
func (led *PrivateLedger) Approve(owner, spender address, amount int64) error {
	if !owner.IsValid() || !spender.IsValid() {
		return ErrInvalidAddress
	}
	if amount < 0 {
		return ErrInvalidAmount
	}

	led.allowances.Set(allowanceKey(owner, spender), amount)

	chain.Emit(
		ApprovalEvent,
		"token", led.token.ID(),
		"owner", string(owner),
		"spender", string(spender),
		"value", strconv.Itoa(int(amount)),
	)

	return nil
}

// Mint increases the total supply of the token and adds the specified amount to the specified address.
// @ requires reads(led.allowances, 1/4)
// @ ensures  reads(led.allowances, 1/4)
// @ ensures  result == nil ==> amount >= 0 &&
// @ balance(led.balances, addr) == old(balance(led.balances, addr)) + amount &&
// @ led.totalSupply == old(led.totalSupply) + amount
func (led *PrivateLedger) Mint(addr address, amount int64) error {
	if !addr.IsValid() {
		return ErrInvalidAddress
	}
	if amount < 0 {
		return ErrInvalidAmount
	}

	// limit amount to MaxInt64 - totalSupply
	if amount > overflow.Sub64p(math.MaxInt64, led.totalSupply) {
		return ErrMintOverflow
	}

	led.totalSupply += amount
	currentBalance := led.balanceOf(addr)
	newBalance := overflow.Add64p(currentBalance, amount)

	led.balances.Set(string(addr), newBalance)

	chain.Emit(
		TransferEvent,
		"token", led.token.ID(),
		"from", "",
		"to", string(addr),
		"value", strconv.Itoa(int(amount)),
	)

	return nil
}

// Burn decreases the total supply of the token and subtracts the specified amount from the specified address.
// @ requires reads(led.allowances, 1/4)
// @ ensures  reads(led.allowances, 1/4)
// @ ensures  result == nil ==> amount >= 0 && old(balance(led.balances, addr)) >= amount &&
// @ balance(led.balances, addr) == old(balance(led.balances, addr)) - amount &&
// @ led.totalSupply == old(led.totalSupply) - amount
func (led *PrivateLedger) Burn(addr address, amount int64) error {
	if !addr.IsValid() {
		return ErrInvalidAddress
	}
	if amount < 0 {
		return ErrInvalidAmount
	}

	currentBalance := led.balanceOf(addr)
	if currentBalance < amount {
		return ErrInsufficientBalance
	}

	led.totalSupply = overflow.Sub64p(led.totalSupply, amount)
	newBalance := overflow.Sub64p(currentBalance, amount)

	if newBalance == 0 {
		led.balances.Remove(string(addr))
	} else {
		led.balances.Set(string(addr), newBalance)
	}

	chain.Emit(
		TransferEvent,
		"token", led.token.ID(),
		"from", string(addr),
		"to", "",
		"value", strconv.Itoa(int(amount)),
	)

	return nil
}

// hasAddr checks if the specified address is a known account in the ledger.
// @ requires reads(Tree(led.balances))
// @ ensures  reads(Tree(led.balances))
func (led PrivateLedger) hasAddr(addr address) bool {
	return led.balances.Has(addr.String())
}

// balanceOf returns the balance of the specified address.
// @ requires reads(Tree(led.balances))
// @ ensures  reads(Tree(led.balances))
// @ ensures  result == balance(led.balances, addr)
func (led PrivateLedger) balanceOf(addr address) int64 {
	balance := led.balances.Get(addr.String())
	if balance == nil {
		return 0
	}
	return balance.(int64)
}

// allowance returns the allowance of the specified owner and spender.
// @ requires reads(Tree(led.allowances))
// @ ensures  reads(Tree(led.allowances))
// @ ensures  result == balance(led.allowances, allowanceKey(owner, spender))
func (led PrivateLedger) allowance(owner, spender address) int64 {
	allowance := led.allowances.Get(allowanceKey(owner, spender))
	if allowance == nil {
		return 0
	}
	return allowance.(int64)
}

// allowanceKey returns the key for the allowance of the specified owner and spender.
// @ pure
func allowanceKey(owner, spender address) string {
	return owner.String() + ":" + spender.String()
}
