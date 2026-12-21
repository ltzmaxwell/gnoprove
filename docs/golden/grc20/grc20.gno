package grc20

// The ledger half of gno.land/p/nt/grc20/v0 (upstream token.gno + types.gno),
// verbatim from corpus/gno.land/p/nt/grc20/v0/ledger.gno; only `// @` lines
// were added. All six exported methods stay: the invariant is owed by each.

import (
	"errors"
	"math"
	"math/overflow"

	"gno.land/p/nt/avl/v0"
)

var (
	ErrInsufficientBalance   = errors.New("insufficient balance")
	ErrInsufficientAllowance = errors.New("insufficient allowance")
	ErrInvalidAddress        = errors.New("invalid address")
	ErrCannotTransferToSelf  = errors.New("cannot send transfer to self")
	ErrMintOverflow          = errors.New("mint overflow")
	ErrInvalidAmount         = errors.New("invalid amount")
)

type PrivateLedger struct {
	// Total supply of the token managed by this ledger.
	totalSupply int64
	// chain.Address -> int64
	balances avl.Tree
	// owner.(chain.Address)+":"+spender.(chain.Address)) -> int64
	allowances avl.Tree
}

// @ use "avl/ledger"
// @ use "std/overflow"

// The type invariants, owed by every exported method on a *PrivateLedger.
// @ invariant PrivateLedger: led.totalSupply == total(led.balances)
// @ invariant PrivateLedger: for each b in led.balances: b <= led.totalSupply
// @ invariant PrivateLedger: for each b in led.balances: b >= 0

// hasAddr checks if the specified address is a known account in the ledger.
// @ requires reads(Tree(led.balances))
// @ ensures  reads(Tree(led.balances))
// @ nopanic
func (led PrivateLedger) hasAddr(addr address) bool {
	return led.balances.Has(addr.String())
}

// balanceOf returns the balance of the specified address.
// @ requires reads(Tree(led.balances))
// @ ensures  reads(Tree(led.balances))
// @ ensures  result == balance(led.balances, addr)
// @ nopanic
func (led PrivateLedger) balanceOf(addr address) int64 {
	balance := led.balances.Get(addr.String())
	if balance == nil {
		return 0
	}
	return balance.(int64)
}

// Transfer transfers tokens from the specified from address to the specified to address.
// @ requires reads(led.allowances, 1/4)
// @ ensures  reads(led.allowances, 1/4)
// @ ensures  unchanged(led.totalSupply)
// @ ensures  from.IsValid() && to.IsValid() && from != to && amount >= 0 &&
// @ old(balance(led.balances, from)) >= amount ==> result == nil
// @ ensures  result == nil ==> from.IsValid() && to.IsValid() && from != to && amount >= 0 && old(balance(led.balances, from)) >= amount &&
// @ balance(led.balances, from) == old(balance(led.balances, from)) - amount &&
// @ balance(led.balances, to) == old(balance(led.balances, to)) + amount
// @ ensures  result != nil ==> unchanged(balance(led.balances, from), balance(led.balances, to))
// @ ensures  for each k, b in led.balances where k != from && k != to: b == old(b)
// @ ensures  total(led.balances) == old(total(led.balances))
// @ nopanic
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

	return nil
}

// Mint increases the total supply of the token and adds the specified amount to the specified address.
// @ requires reads(led.allowances, 1/4)
// @ ensures  reads(led.allowances, 1/4)
// @ ensures  addr.IsValid() && amount >= 0 && amount <= 9223372036854775807 - old(led.totalSupply) ==> result == nil
// @ ensures  result == nil ==> addr.IsValid() && amount >= 0 &&
// @ balance(led.balances, addr) == old(balance(led.balances, addr)) + amount &&
// @ led.totalSupply == old(led.totalSupply) + amount
// @ ensures  result != nil ==> unchanged(led.totalSupply) && unchanged(balance(led.balances, addr))
// @ ensures  for each k, b in led.balances where k != addr: b == old(b)
// @ nopanic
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

	return nil
}

// Burn decreases the total supply of the token and subtracts the specified amount from the specified address.
// @ requires reads(led.allowances, 1/4)
// @ ensures  reads(led.allowances, 1/4)
// @ ensures  addr.IsValid() && amount >= 0 && old(balance(led.balances, addr)) >= amount ==> result == nil
// @ ensures  result == nil ==> addr.IsValid() && amount >= 0 && old(balance(led.balances, addr)) >= amount &&
// @ balance(led.balances, addr) == old(balance(led.balances, addr)) - amount &&
// @ led.totalSupply == old(led.totalSupply) - amount
// @ ensures  result != nil ==> unchanged(led.totalSupply) && unchanged(balance(led.balances, addr))
// @ ensures  for each k, b in led.balances where k != addr: b == old(b)
// @ nopanic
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

	return nil
}

// allowanceKey returns the key for the allowance of the specified owner and spender.
// @ pure
// @ nopanic
func allowanceKey(owner, spender address) string {
	return owner.String() + ":" + spender.String()
}

// allowance returns the allowance of the specified owner and spender.
// @ requires reads(Tree(led.allowances))
// @ ensures  reads(Tree(led.allowances))
// @ ensures  result == balance(led.allowances, allowanceKey(owner, spender))
// @ nopanic
func (led PrivateLedger) allowance(owner, spender address) int64 {
	allowance := led.allowances.Get(allowanceKey(owner, spender))
	if allowance == nil {
		return 0
	}
	return allowance.(int64)
}

// SpendAllowance decreases the allowance of the specified owner and spender.
//
// It writes the allowance tree and nothing else. Separation logic gives
// that for free: the invariant hands it only a read share of the balances,
// so a caller keeps whatever it knew about them across this call.
// @ requires reads(led.allowances, 1/8) && owns(Tree(led.allowances))
// @ ensures  reads(led.allowances, 1/8) && owns(Tree(led.allowances))
// @ ensures  owner.IsValid() && spender.IsValid() && amount >= 0 && old(balance(led.allowances, allowanceKey(owner, spender))) >= amount ==> result == nil
// @ ensures  result == nil ==> owner.IsValid() && spender.IsValid() && amount >= 0 &&
// @ old(balance(led.allowances, allowanceKey(owner, spender))) >= amount &&
// @ balance(led.allowances, allowanceKey(owner, spender)) == old(balance(led.allowances, allowanceKey(owner, spender))) - amount
// @ ensures  result != nil ==> unchanged(balance(led.allowances, allowanceKey(owner, spender)))
// @ ensures  for each k, b in led.allowances where k != allowanceKey(owner, spender): b == old(b)
// @ nopanic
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

// TransferFrom transfers tokens from the specified owner to the specified to address.
// It first checks if the owner has sufficient balance and then decreases the allowance.
//
// The claim under test is the comment inside: that the balance check makes
// the later Transfer unable to fail. If it could fail, the allowance would
// already be spent and the tokens would not have moved.
// @ requires reads(led.allowances) && owns(Tree(led.allowances))
// @ ensures  reads(led.allowances) && owns(Tree(led.allowances))
// @ ensures  owner.IsValid() && spender.IsValid() && to.IsValid() && owner != to && amount >= 0 &&
// @ old(balance(led.balances, owner)) >= amount &&
// @ old(balance(led.allowances, allowanceKey(owner, spender))) >= amount ==> result == nil
// @ ensures  result == nil ==> owner.IsValid() && spender.IsValid() && to.IsValid() && owner != to && amount >= 0 &&
// @ old(balance(led.balances, owner)) >= amount &&
// @ balance(led.balances, owner) == old(balance(led.balances, owner)) - amount &&
// @ balance(led.balances, to) == old(balance(led.balances, to)) + amount
// @ ensures  result == nil ==> old(balance(led.allowances, allowanceKey(owner, spender))) >= amount &&
// @ balance(led.allowances, allowanceKey(owner, spender)) == old(balance(led.allowances, allowanceKey(owner, spender))) - amount
// @ ensures  result != nil ==> unchanged(balance(led.balances, owner), balance(led.balances, to))
// @ ensures  result != nil ==> unchanged(balance(led.allowances, allowanceKey(owner, spender)))
// @ ensures  for each k, b in led.balances where k != owner && k != to: b == old(b)
// @ ensures  for each k, b in led.allowances where k != allowanceKey(owner, spender): b == old(b)
// @ nopanic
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
// @ ensures  owner.IsValid() && spender.IsValid() && amount >= 0 ==> result == nil
// @ ensures  result == nil ==> owner.IsValid() && spender.IsValid() && amount >= 0 && balance(led.allowances, allowanceKey(owner, spender)) == amount
// @ ensures  result != nil ==> unchanged(balance(led.allowances, allowanceKey(owner, spender)))
// @ ensures  for each k, b in led.allowances where k != allowanceKey(owner, spender): b == old(b)
// @ nopanic
func (led *PrivateLedger) Approve(owner, spender address, amount int64) error {
	if !owner.IsValid() || !spender.IsValid() {
		return ErrInvalidAddress
	}
	if amount < 0 {
		return ErrInvalidAmount
	}

	led.allowances.Set(allowanceKey(owner, spender), amount)

	return nil
}
