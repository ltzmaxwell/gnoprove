package grc721

// Verified through gnoprove. Every code line below is copied VERBATIM from
// examples/gno.land/p/nt/grc721/v0 (token.gno and types.gno); the only
// additions are `// @` comment lines, which Go and GnoVM ignore.
//
// What is proved, as invariants every exported method keeps: a token id has
// one owner, a valid address; an address's balance is the number of ids it
// owns (absent at zero); a token approval exists only for a live token.
// TransferFrom succeeds only for the owner, the approved address or an
// approved operator; it, Mint and Burn write the trees before the hooks run.
// The ext.OnMint/OnTransfer/OnBurn hooks may re-enter (RE-ENTERED): what
// holds after one is the invariants, so "afterwards" is proved for a ledger
// with no extension registered. Left out: NewToken (a zero avl.Tree field
// has no model), RegisterExtension, and Token's ledger field: every write
// through it upstream is a call to an exported method here.

import (
	"chain"
	"errors"
	"math/overflow"
	"strconv"

	"gno.land/p/nt/avl/v0"
)

type TokenID string

// @ ensures result == string(t)
func (t TokenID) String() string { return string(t) }

type Extension interface {
	ExtensionKind() string // unique; duplicates rejected at register
	OnMint(to address, tid TokenID)
	OnTransfer(from, to address, tid TokenID)
	OnBurn(tid TokenID)
}

type Token struct {
	id     string // raw creation pkgpath + "." + symbol + "." + id
	name   string
	symbol string
	// origRealm is the PkgPath of the realm that created the token, captured
	// unforgeably in NewToken. A frame-relative teller only works there.
	origRealm string
}

type PrivateLedger struct {
	token             *Token
	totalSupply       int64
	owners            avl.Tree // TokenID -> owner address
	balances          avl.Tree // owner address -> int64
	tokenApprovals    avl.Tree // TokenID -> approved address
	operatorApprovals avl.Tree // "owner:operator" -> bool
	extensions        []Extension
}

var (
	ErrInvalidTokenId             = errors.New("invalid token id")
	ErrInvalidAddress             = errors.New("invalid address")
	ErrApprovalToCurrentOwner     = errors.New("approval to current owner")
	ErrCannotTransferToSelf       = errors.New("cannot send transfer to self")
	ErrTransferFromIncorrectOwner = errors.New("transfer from incorrect owner")
	ErrCallerIsNotOwnerOrApproved = errors.New("caller is not token owner or approved")
	ErrTokenIdAlreadyExists       = errors.New("token id already exists")
)

const (
	// Mint emits from empty addr; burn emits to empty addr (EIP-721).
	TransferEvent       = "Transfer"
	ApprovalEvent       = "Approval"
	ApprovalForAllEvent = "ApprovalForAll"
)

var zeroAddress = address("")

// @ use "avl/map" PrivateLedger

// One owner per token id, a valid address; balances count owned ids.
// @ invariant PrivateLedger: for each k, o in led.owners: o == nil || (o == any(o.(address)) && o.(address).IsValid())
// @ invariant PrivateLedger: for each k, b in led.balances: countOf(led.owners, any(address(k))) == 0 ==> b == nil
// @ invariant PrivateLedger: for each k, b in led.balances: countOf(led.owners, any(address(k))) > 0 ==> b == any(int64(countOf(led.owners, any(address(k)))))
// @ invariant PrivateLedger: for each k, a in led.tokenApprovals: a == nil || (a == any(a.(address)) && stored(led.owners, k) != nil)
// @ invariant PrivateLedger: for each k, b in led.operatorApprovals: b == nil || b == any(true)

// @ requires reads(led.token)
// @ ensures  reads(led.token) && result == led.token
func (led *PrivateLedger) ReadToken() *Token { return led.token }

// @ requires reads(led.token) && reads(led.token.id) && owns(led.totalSupply)
// @ ensures  reads(led.token) && reads(led.token.id) && owns(led.totalSupply)
// @ requires ownsAll(led.extensions)
// @ ensures  ownsAll(led.extensions)
// @ ensures  old(stored(led.owners, string(tid))) != nil ==> result != nil
// @ ensures  result == nil ==> old(stored(led.owners, string(tid))) == nil && to.IsValid() && tid != ""
// @ ensures  result == nil && old(len(led.extensions)) == 0 ==> stored(led.owners, string(tid)) == any(to)
func (led *PrivateLedger) Mint(to address, tid TokenID) error {
	if !to.IsValid() {
		return ErrInvalidAddress
	}

	if tid == "" {
		return ErrInvalidTokenId
	}

	if led.exists(tid) {
		return ErrTokenIdAlreadyExists
	}

	led.balances.Set(to.String(), overflow.Add64p(led.balanceOf(to), 1))
	led.owners.Set(tid.String(), to)
	led.totalSupply = overflow.Add64p(led.totalSupply, 1)

	// @ invariant ownsAll(led.extensions) && reads(led.token) && reads(led.token.id) && owns(led.totalSupply)
	// @ invariant reads(led.owners, 1/2) && owns(MapTree(led.owners)) && reads(led.balances, 1/2) && owns(MapTree(led.balances)) && reads(led.tokenApprovals, 1/2) && reads(MapTree(led.tokenApprovals), 1/2) && reads(led.operatorApprovals, 1/2) && reads(MapTree(led.operatorApprovals), 1/2)
	// @ invariant for each k, o in led.owners: o == nil || (o == any(o.(address)) && o.(address).IsValid())
	// @ invariant for each k, b in led.balances: countOf(led.owners, any(address(k))) == 0 ==> b == nil
	// @ invariant for each k, b in led.balances: countOf(led.owners, any(address(k))) > 0 ==> b == any(int64(countOf(led.owners, any(address(k)))))
	// @ invariant for each k, a in led.tokenApprovals: a == nil || (a == any(a.(address)) && stored(led.owners, k) != nil)
	// @ invariant for each k, b in led.operatorApprovals: b == nil || b == any(true)
	// @ invariant old(len(led.extensions)) == 0 ==> len(led.extensions) == 0 && stored(led.owners, string(tid)) == any(to)
	for _, ext := range led.extensions {
		ext.OnMint(to, tid)
	}

	// Mint emits Transfer from the empty address (EIP-721); indexers reconstruct ownership from Transfer alone.
	chain.Emit(
		TransferEvent,
		"token", led.token.id,
		"from", "",
		"to", to.String(),
		"tokenId", tid.String(),
	)

	return nil
}

// Fans OnBurn out to every extension so per-token state cannot resurface if tid is re-minted.
// @ requires reads(led.token) && reads(led.token.id) && owns(led.totalSupply)
// @ ensures  reads(led.token) && reads(led.token.id) && owns(led.totalSupply)
// @ requires ownsAll(led.extensions)
// @ ensures  ownsAll(led.extensions)
// @ ensures  result == nil ==> old(stored(led.owners, string(tid))) != nil
// @ ensures  old(stored(led.owners, string(tid))) != nil ==> result == nil
// @ ensures  result == nil && old(len(led.extensions)) == 0 ==> stored(led.owners, string(tid)) == nil && stored(led.tokenApprovals, string(tid)) == nil
func (led *PrivateLedger) Burn(tid TokenID) error {
	owner, err := led.ownerOf(tid)
	if err != nil {
		return err
	}

	tidStr := tid.String()
	led.tokenApprovals.Remove(tidStr)
	led.setBalance(owner, overflow.Sub64p(led.balanceOf(owner), 1))
	led.owners.Remove(tidStr)
	led.totalSupply = overflow.Sub64p(led.totalSupply, 1)

	// @ invariant ownsAll(led.extensions) && reads(led.token) && reads(led.token.id) && owns(led.totalSupply)
	// @ invariant reads(led.owners, 1/2) && owns(MapTree(led.owners)) && reads(led.balances, 1/2) && owns(MapTree(led.balances)) && reads(led.tokenApprovals, 1/2) && owns(MapTree(led.tokenApprovals)) && reads(led.operatorApprovals, 1/2) && reads(MapTree(led.operatorApprovals), 1/2)
	// @ invariant for each k, o in led.owners: o == nil || (o == any(o.(address)) && o.(address).IsValid())
	// @ invariant for each k, b in led.balances: countOf(led.owners, any(address(k))) == 0 ==> b == nil
	// @ invariant for each k, b in led.balances: countOf(led.owners, any(address(k))) > 0 ==> b == any(int64(countOf(led.owners, any(address(k)))))
	// @ invariant for each k, a in led.tokenApprovals: a == nil || (a == any(a.(address)) && stored(led.owners, k) != nil)
	// @ invariant for each k, b in led.operatorApprovals: b == nil || b == any(true)
	// @ invariant old(len(led.extensions)) == 0 ==> len(led.extensions) == 0 && stored(led.owners, string(tid)) == nil && stored(led.tokenApprovals, string(tid)) == nil
	for _, ext := range led.extensions {
		ext.OnBurn(tid)
	}

	// Burn emits Transfer to the empty address (EIP-721).
	chain.Emit(
		TransferEvent,
		"token", led.token.id,
		"from", owner.String(),
		"to", "",
		"tokenId", tidStr,
	)

	return nil
}

// caller must own tid or be an approved operator of the owner.
// EIP-721: approving the zero address clears (revokes) any single-token approval.
// @ requires reads(led.token) && reads(led.token.id)
// @ ensures  reads(led.token) && reads(led.token.id)
// @ ensures  result == nil ==> old(stored(led.owners, string(tid))) != nil && old(stored(led.owners, string(tid))) != any(to) &&
// @ (old(stored(led.owners, string(tid))) == any(caller) || stored(led.operatorApprovals, operatorKey(old(stored(led.owners, string(tid))).(address), caller)) == any(true))
// @ ensures  result == nil && to == zeroAddress ==> stored(led.tokenApprovals, string(tid)) == nil
// @ ensures  result == nil && to != zeroAddress ==> stored(led.tokenApprovals, string(tid)) == any(to)
func (led *PrivateLedger) Approve(caller, to address, tid TokenID) error {
	revoke := to == zeroAddress
	if !revoke && !to.IsValid() {
		return ErrInvalidAddress
	}

	owner, err := led.ownerOf(tid)
	if err != nil {
		return err
	}

	if owner == to {
		return ErrApprovalToCurrentOwner
	}

	if caller != owner && !led.isApprovedForAll(owner, caller) {
		return ErrCallerIsNotOwnerOrApproved
	}

	if revoke {
		led.tokenApprovals.Remove(tid.String())
	} else {
		led.tokenApprovals.Set(tid.String(), to)
	}

	chain.Emit(
		ApprovalEvent,
		"token", led.token.id,
		"owner", owner.String(),
		"to", to.String(), // empty for a revoke
		"tokenId", tid.String(),
	)

	return nil
}

// @ requires reads(led.token) && reads(led.token.id)
// @ ensures  reads(led.token) && reads(led.token.id)
// @ ensures  result == nil && approved ==> stored(led.operatorApprovals, operatorKey(owner, operator)) == any(true)
// @ ensures  result == nil && !approved ==> stored(led.operatorApprovals, operatorKey(owner, operator)) == nil
// @ ensures  result != nil ==> unchanged(stored(led.operatorApprovals, operatorKey(owner, operator)))
func (led *PrivateLedger) SetApprovalForAll(owner, operator address, approved bool) error {
	if !owner.IsValid() || !operator.IsValid() {
		return ErrInvalidAddress
	}

	if owner == operator {
		return ErrApprovalToCurrentOwner
	}

	key := operatorKey(owner, operator)
	if approved {
		led.operatorApprovals.Set(key, approved)
	} else {
		led.operatorApprovals.Remove(key)
	}

	chain.Emit(
		ApprovalForAllEvent,
		"token", led.token.id,
		"owner", owner.String(),
		"to", operator.String(),
		"approved", strconv.FormatBool(approved),
	)

	return nil
}

// spender must own or be approved for tid; callers derive it from a trusted per-frame identity.
// @ requires reads(led.token) && reads(led.token.id)
// @ ensures  reads(led.token) && reads(led.token.id)
// @ requires ownsAll(led.extensions)
// @ ensures  ownsAll(led.extensions)
// @ ensures  result == nil ==> old(stored(led.owners, string(tid))) == any(from) && from != to && to.IsValid() &&
// @ (spender == from || old(stored(led.tokenApprovals, string(tid))) == any(spender) ||
// @ old(stored(led.operatorApprovals, operatorKey(from, spender))) == any(true))
// @ ensures  result == nil && old(len(led.extensions)) == 0 ==> stored(led.owners, string(tid)) == any(to) && stored(led.tokenApprovals, string(tid)) == nil
// @ ensures  for each k, b in led.operatorApprovals where old(len(led.extensions)) == 0: same(b, old(b))
func (led *PrivateLedger) TransferFrom(spender, from, to address, tid TokenID) error {
	if !led.isApprovedOrOwner(spender, tid) {
		return ErrCallerIsNotOwnerOrApproved
	}

	return led.transfer(from, to, tid)
}

// @ requires reads(led.token) && reads(led.token.id)
// @ ensures  reads(led.token) && reads(led.token.id)
// @ requires ownsAll(led.extensions)
// @ ensures  ownsAll(led.extensions)
// @ requires reads(led.owners, 1/4) && owns(MapTree(led.owners)) && reads(led.balances, 1/4) && owns(MapTree(led.balances)) && reads(led.tokenApprovals, 1/4) && owns(MapTree(led.tokenApprovals))
// @ ensures  reads(led.owners, 1/4) && owns(MapTree(led.owners)) && reads(led.balances, 1/4) && owns(MapTree(led.balances)) && reads(led.tokenApprovals, 1/4) && owns(MapTree(led.tokenApprovals))
// @ requires reads(led.operatorApprovals, 1/4) && reads(MapTree(led.operatorApprovals), 3/8)
// @ ensures  reads(led.operatorApprovals, 1/4) && reads(MapTree(led.operatorApprovals), 3/8)
// @ requires for each k, o in led.owners: o == nil || (o == any(o.(address)) && o.(address).IsValid())
// @ ensures  for each k, o in led.owners: o == nil || (o == any(o.(address)) && o.(address).IsValid())
// @ requires for each k, b in led.balances: countOf(led.owners, any(address(k))) == 0 ==> b == nil
// @ ensures  for each k, b in led.balances: countOf(led.owners, any(address(k))) == 0 ==> b == nil
// @ requires for each k, b in led.balances: countOf(led.owners, any(address(k))) > 0 ==> b == any(int64(countOf(led.owners, any(address(k)))))
// @ ensures  for each k, b in led.balances: countOf(led.owners, any(address(k))) > 0 ==> b == any(int64(countOf(led.owners, any(address(k)))))
// @ requires for each k, a in led.tokenApprovals: a == nil || (a == any(a.(address)) && stored(led.owners, k) != nil)
// @ ensures  for each k, a in led.tokenApprovals: a == nil || (a == any(a.(address)) && stored(led.owners, k) != nil)
// @ requires for each k, b in led.operatorApprovals: b == nil || b == any(true)
// @ ensures  for each k, b in led.operatorApprovals: b == nil || b == any(true)
// @ ensures  result == nil ==> old(stored(led.owners, string(tid))) == any(from) && from != to && to.IsValid()
// @ ensures  result == nil && old(len(led.extensions)) == 0 ==> stored(led.owners, string(tid)) == any(to) && stored(led.tokenApprovals, string(tid)) == nil
// @ ensures  for each k, b in led.operatorApprovals where old(len(led.extensions)) == 0: same(b, old(b))
func (led *PrivateLedger) transfer(from, to address, tid TokenID) error {
	if !from.IsValid() || !to.IsValid() {
		return ErrInvalidAddress
	}

	if from == to {
		return ErrCannotTransferToSelf
	}

	owner, err := led.ownerOf(tid)
	if err != nil {
		return err
	}

	if owner != from {
		return ErrTransferFromIncorrectOwner
	}

	tidStr := tid.String()
	led.tokenApprovals.Remove(tidStr)
	led.setBalance(from, overflow.Sub64p(led.balanceOf(from), 1))
	led.setBalance(to, overflow.Add64p(led.balanceOf(to), 1))
	led.owners.Set(tidStr, to)

	// @ invariant ownsAll(led.extensions) && reads(led.token) && reads(led.token.id)
	// @ invariant reads(led.owners, 1/4) && owns(MapTree(led.owners)) && reads(led.balances, 1/4) && owns(MapTree(led.balances)) && reads(led.tokenApprovals, 1/4) && owns(MapTree(led.tokenApprovals)) && reads(led.operatorApprovals, 1/4) && reads(MapTree(led.operatorApprovals), 3/8)
	// @ invariant for each k, o in led.owners: o == nil || (o == any(o.(address)) && o.(address).IsValid())
	// @ invariant for each k, b in led.balances: countOf(led.owners, any(address(k))) == 0 ==> b == nil
	// @ invariant for each k, b in led.balances: countOf(led.owners, any(address(k))) > 0 ==> b == any(int64(countOf(led.owners, any(address(k)))))
	// @ invariant for each k, a in led.tokenApprovals: a == nil || (a == any(a.(address)) && stored(led.owners, k) != nil)
	// @ invariant for each k, b in led.operatorApprovals: b == nil || b == any(true)
	// @ invariant old(len(led.extensions)) == 0 ==> len(led.extensions) == 0 && stored(led.owners, string(tid)) == any(to) && stored(led.tokenApprovals, string(tid)) == nil
	// @ invariant for each k, b in led.operatorApprovals where old(len(led.extensions)) == 0: same(b, old(b))
	for _, ext := range led.extensions {
		ext.OnTransfer(from, to, tid)
	}

	chain.Emit(
		TransferEvent,
		"token", led.token.id,
		"from", from.String(),
		"to", to.String(),
		"tokenId", tidStr,
	)

	return nil
}

// @ requires reads(led.owners, 1/8) && reads(MapTree(led.owners), 3/8)
// @ ensures  reads(led.owners, 1/8) && reads(MapTree(led.owners), 3/8)
// @ requires for each k, o in led.owners: o == nil || (o == any(o.(address)) && o.(address).IsValid())
// @ ensures  stored(led.owners, string(tid)) == nil ==> result2 != nil
// @ ensures  stored(led.owners, string(tid)) != nil ==> result2 == nil && stored(led.owners, string(tid)) == any(result)
func (led *PrivateLedger) ownerOf(tid TokenID) (address, error) {
	owner := led.owners.Get(tid.String())
	if owner == nil {
		return zeroAddress, ErrInvalidTokenId
	}

	return owner.(address), nil
}

// @ requires reads(led.owners, 1/8) && reads(MapTree(led.owners), 3/8) && reads(led.balances, 1/8) && reads(MapTree(led.balances), 3/8)
// @ ensures  reads(led.owners, 1/8) && reads(MapTree(led.owners), 3/8) && reads(led.balances, 1/8) && reads(MapTree(led.balances), 3/8)
// @ requires countOf(led.owners, any(addr)) == 0 ==> stored(led.balances, string(addr)) == nil
// @ requires countOf(led.owners, any(addr)) > 0 ==> stored(led.balances, string(addr)) == any(int64(countOf(led.owners, any(addr))))
// @ ensures  result == countOf(led.owners, any(addr))
func (led *PrivateLedger) balanceOf(addr address) int64 {
	balance := led.balances.Get(addr.String())
	if balance == nil {
		return 0
	}

	return balance.(int64)
}

// @ requires reads(led.balances, 1/8) && owns(MapTree(led.balances))
// @ ensures  reads(led.balances, 1/8) && owns(MapTree(led.balances))
// @ ensures  balance == 0 ==> stored(led.balances, string(addr)) == nil
// @ ensures  balance != 0 ==> stored(led.balances, string(addr)) == any(balance)
// @ ensures  for each k, b in led.balances where k != string(addr): same(b, old(b))
func (led *PrivateLedger) setBalance(addr address, balance int64) {
	if balance == 0 {
		led.balances.Remove(addr.String())

		return
	}

	led.balances.Set(addr.String(), balance)
}

// @ requires reads(led.operatorApprovals, 1/16) && reads(MapTree(led.operatorApprovals), 5/16)
// @ ensures  reads(led.operatorApprovals, 1/16) && reads(MapTree(led.operatorApprovals), 5/16)
// @ requires for each k, b in led.operatorApprovals: b == nil || b == any(true)
// @ ensures  result == (stored(led.operatorApprovals, operatorKey(owner, operator)) == any(true))
func (led *PrivateLedger) isApprovedForAll(owner, operator address) bool {
	approved := led.operatorApprovals.Get(operatorKey(owner, operator))
	if approved == nil {
		return false
	}

	return approved.(bool)
}

// @ requires reads(led.owners, 1/8) && reads(MapTree(led.owners), 3/8) && reads(led.operatorApprovals, 1/8) && reads(MapTree(led.operatorApprovals), 3/8) && reads(led.tokenApprovals, 1/8) && reads(MapTree(led.tokenApprovals), 3/8)
// @ ensures  reads(led.owners, 1/8) && reads(MapTree(led.owners), 3/8) && reads(led.operatorApprovals, 1/8) && reads(MapTree(led.operatorApprovals), 3/8) && reads(led.tokenApprovals, 1/8) && reads(MapTree(led.tokenApprovals), 3/8)
// @ requires for each k, o in led.owners: o == nil || (o == any(o.(address)) && o.(address).IsValid())
// @ requires for each k, a in led.tokenApprovals: a == nil || (a == any(a.(address)) && stored(led.owners, k) != nil)
// @ requires for each k, b in led.operatorApprovals: b == nil || b == any(true)
// @ ensures  result == (stored(led.owners, string(tid)) != nil && (stored(led.owners, string(tid)) == any(addr) ||
// @ stored(led.operatorApprovals, operatorKey(stored(led.owners, string(tid)).(address), addr)) == any(true) ||
// @ stored(led.tokenApprovals, string(tid)) == any(addr)))
func (led *PrivateLedger) isApprovedOrOwner(addr address, tid TokenID) bool {
	owner := led.owners.Get(tid.String())
	if owner == nil {
		return false
	}

	ownerAddr := owner.(address)
	if addr == ownerAddr || led.isApprovedForAll(ownerAddr, addr) {
		return true
	}

	approved := led.tokenApprovals.Get(tid.String())

	return approved != nil && approved.(address) == addr
}

// @ requires reads(led.owners, 1/8) && reads(MapTree(led.owners), 3/8)
// @ ensures  reads(led.owners, 1/8) && reads(MapTree(led.owners), 3/8)
// @ ensures  result == (stored(led.owners, string(tid)) != nil)
func (led *PrivateLedger) exists(tid TokenID) bool {
	return led.owners.Has(tid.String())
}

// @ pure
func operatorKey(owner, operator address) string {
	return owner.String() + ":" + operator.String()
}
