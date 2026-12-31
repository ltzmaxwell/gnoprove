package grc721

// The tellers of p/nt/grc721/v0 with what they call: verbatim from
// tellers.gno, types.gno and token.gno but for `// @` lines. Proved: a
// readonly teller (no accountFn) writes nothing and returns ErrReadonly; a
// teller that is not frame-relative passes guardHome; a sub-account slug ""
// is the realm itself; the ledger calls behind them are memory safe, and
// TransferFrom moves a token only for its owner, approved address or
// operator. No ledger invariant here: Token.ledger holds the ledger, so its
// facts are the callers' (ledger.gno proves them kept). Left out: Mint,
// Burn, RegisterExtension, ReadToken, NewToken, RenderHome, KnownAccounts.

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

// A Teller is a capability that acts as some account whenever it writes.
// IsCanonicalTeller confirms a Teller was minted by this package — an embedding
// forgery fails the check — but it does NOT reveal which account the Teller acts
// as: a caller-scoped CallerTeller and the admin-grade ImpersonateTeller (which
// acts as an arbitrary address) are both canonical. So it is an authenticity
// check on the implementation, not an authorization guard on the acting account;
// a caller accepting a Teller from outside must still establish, out of band, what
// account that Teller is entitled to act as.
// safeTransferFrom is omitted: EIP-721's receiver check needs a registry, and aliasing it would imply false safety.
type Teller interface {
	GetName() string
	GetSymbol() string
	ID() string
	TotalSupply() int64
	BalanceOf(owner address) (int64, error)
	OwnerOf(tid TokenID) (address, error)
	GetApproved(tid TokenID) (address, error)
	IsApprovedForAll(owner, operator address) bool

	Approve(_ int, rlm realm, to address, tid TokenID) error
	SetApprovalForAll(_ int, rlm realm, operator address, approved bool) error
	TransferFrom(_ int, rlm realm, from, to address, tid TokenID) error
}

// Extension hooks fire on every mint/transfer/burn. This is a trust grant to the
// issuer, not an EIP-721 feature: only the issuer can attach one (RegisterExtension
// holds the PrivateLedger), but once attached the hook runs arbitrary issuer code on
// every movement, a panic in OnMint/OnTransfer/OnBurn aborts the transaction before
// the movement is announced — an implicit veto over transfers — and gas scales
// linearly with the extension count. Hooks run after the ledger write so they observe
// the post-movement state; only a caller that recovers from the panic keeps that write.
// Holders of a collection's tokens are therefore trusting the issuer not to freeze or
// tax movement through this surface. Hooks take no rlm params (they cannot capture cur);
// attach only via RegisterExtension.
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
	ledger *PrivateLedger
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
	ErrTokenIdNotApproved         = errors.New("token id not approved for anyone")
	ErrApprovalToCurrentOwner     = errors.New("approval to current owner")
	ErrCannotTransferToSelf       = errors.New("cannot send transfer to self")
	ErrTransferFromIncorrectOwner = errors.New("transfer from incorrect owner")
	ErrCallerIsNotOwnerOrApproved = errors.New("caller is not token owner or approved")
	ErrReadonly                   = errors.New("teller is readonly")
	ErrSpoofedRealm               = errors.New("rlm does not match the current crossing frame")
	ErrForeignCallerTeller        = errors.New("frame-relative teller used outside the token's realm")
)

const (
	// Mint emits from empty addr; burn emits to empty addr (EIP-721).
	TransferEvent       = "Transfer"
	ApprovalEvent       = "Approval"
	ApprovalForAllEvent = "ApprovalForAll"
)

var zeroAddress = address("")

// @ use "avl/map" PrivateLedger

/*@
contract AccountFn(a0 int, rlm realm) address
@*/

type fnTeller struct {
	// @ slot AccountFn
	accountFn func(_ int, rlm realm) address
	// homeGuard marks a frame-relative teller, whose writes are confined to
	// the token's own realm. See fnTeller.guardHome.
	homeGuard bool
	*Token
}

var _ Teller = (*fnTeller)(nil)

// IsCanonicalTeller reports whether t was minted by this package, rejecting Tellers
// forged by embedding *fnTeller in a wrapper. It does NOT discriminate by capability
// grade: CallerTeller, ReadonlyTeller, RealmTeller, RealmSubTeller and the admin-grade
// ImpersonateTeller all return true. Do not treat a true result as proof that a Teller
// is a caller-scoped capability — establish the acting account separately.
func IsCanonicalTeller(t Teller) bool {
	_, ok := t.(*fnTeller)
	return ok
}

// @ requires reads(tok.name)
// @ ensures  reads(tok.name)
// @ ensures  result == tok.name
func (tok *Token) GetName() string { return tok.name }

// @ requires reads(tok.symbol)
// @ ensures  reads(tok.symbol)
// @ ensures  result == tok.symbol
func (tok *Token) GetSymbol() string { return tok.symbol }

// @ requires reads(tok.id)
// @ ensures  reads(tok.id)
// @ ensures  result == tok.id
func (tok *Token) ID() string { return tok.id }

// @ requires reads(tok.ledger) && reads(tok.ledger.totalSupply)
// @ ensures  reads(tok.ledger) && reads(tok.ledger.totalSupply)
// @ ensures  result == tok.ledger.totalSupply
func (tok *Token) TotalSupply() int64 { return tok.ledger.totalSupply }

// EIP-721: balanceOf throws for queries about the zero address,
// since NFTs assigned to it are considered invalid.
// @ requires reads(tok.ledger) && reads(tok.ledger.owners) && reads(MapTree(tok.ledger.owners)) && reads(tok.ledger.balances) && reads(MapTree(tok.ledger.balances))
// @ ensures  reads(tok.ledger) && reads(tok.ledger.owners) && reads(MapTree(tok.ledger.owners)) && reads(tok.ledger.balances) && reads(MapTree(tok.ledger.balances))
// @ requires for each k, b in tok.ledger.balances: countOf(tok.ledger.owners, any(address(k))) == 0 ==> b == nil
// @ requires for each k, b in tok.ledger.balances: countOf(tok.ledger.owners, any(address(k))) > 0 ==> b == any(int64(countOf(tok.ledger.owners, any(address(k)))))
// @ ensures  !addr.IsValid() ==> result2 != nil
// @ ensures  result2 == nil ==> result == countOf(tok.ledger.owners, any(addr))
func (tok *Token) BalanceOf(addr address) (int64, error) {
	if !addr.IsValid() {
		return 0, ErrInvalidAddress
	}

	return tok.ledger.balanceOf(addr), nil
}

// @ requires reads(tok.ledger) && reads(tok.ledger.owners) && reads(MapTree(tok.ledger.owners))
// @ ensures  reads(tok.ledger) && reads(tok.ledger.owners) && reads(MapTree(tok.ledger.owners))
// @ requires for each k, o in tok.ledger.owners: o == nil || (o == any(o.(address)) && o.(address).IsValid())
// @ ensures  stored(tok.ledger.owners, string(tid)) == nil ==> result2 != nil
// @ ensures  stored(tok.ledger.owners, string(tid)) != nil ==> result2 == nil && stored(tok.ledger.owners, string(tid)) == any(result)
func (tok *Token) OwnerOf(tid TokenID) (address, error) { return tok.ledger.ownerOf(tid) }

// EIP-721: getApproved throws for a token that is not a valid NFT, so a missing
// token is ErrInvalidTokenId and a live but unapproved one is ErrTokenIdNotApproved.
// @ requires reads(tok.ledger) && reads(tok.ledger.owners) && reads(MapTree(tok.ledger.owners)) && reads(tok.ledger.tokenApprovals) && reads(MapTree(tok.ledger.tokenApprovals))
// @ ensures  reads(tok.ledger) && reads(tok.ledger.owners) && reads(MapTree(tok.ledger.owners)) && reads(tok.ledger.tokenApprovals) && reads(MapTree(tok.ledger.tokenApprovals))
// @ requires for each k, a in tok.ledger.tokenApprovals: a == nil || (a == any(a.(address)) && stored(tok.ledger.owners, k) != nil)
// @ ensures  result2 == nil ==> stored(tok.ledger.owners, string(tid)) != nil && stored(tok.ledger.tokenApprovals, string(tid)) == any(result)
// @ ensures  stored(tok.ledger.owners, string(tid)) == nil || stored(tok.ledger.tokenApprovals, string(tid)) == nil ==> result2 != nil
func (tok *Token) GetApproved(tid TokenID) (address, error) {
	if !tok.ledger.exists(tid) {
		return zeroAddress, ErrInvalidTokenId
	}

	addr := tok.ledger.tokenApprovals.Get(tid.String())
	if addr == nil {
		return zeroAddress, ErrTokenIdNotApproved
	}

	return addr.(address), nil
}

// @ requires reads(tok.ledger) && reads(tok.ledger.operatorApprovals) && reads(MapTree(tok.ledger.operatorApprovals))
// @ ensures  reads(tok.ledger) && reads(tok.ledger.operatorApprovals) && reads(MapTree(tok.ledger.operatorApprovals))
// @ requires for each k, b in tok.ledger.operatorApprovals: b == nil || b == any(true)
// @ ensures  result == (stored(tok.ledger.operatorApprovals, operatorKey(owner, operator)) == any(true))
func (tok *Token) IsApprovedForAll(owner, operator address) bool {
	return tok.ledger.isApprovedForAll(owner, operator)
}

// spender must own or be approved for tid; callers derive it from a trusted per-frame identity.
// @ requires reads(led.token) && reads(led.token.id)
// @ ensures  reads(led.token) && reads(led.token.id)
// @ requires ownsAll(led.extensions)
// @ ensures  ownsAll(led.extensions)
// @ requires reads(led.owners) && owns(MapTree(led.owners)) && reads(led.balances) && owns(MapTree(led.balances)) && reads(led.tokenApprovals) && owns(MapTree(led.tokenApprovals)) && reads(led.operatorApprovals) && reads(MapTree(led.operatorApprovals))
// @ ensures  reads(led.owners) && owns(MapTree(led.owners)) && reads(led.balances) && owns(MapTree(led.balances)) && reads(led.tokenApprovals) && owns(MapTree(led.tokenApprovals)) && reads(led.operatorApprovals) && reads(MapTree(led.operatorApprovals))
// @ requires for each k, o in led.owners: o == nil || (o == any(o.(address)) && o.(address).IsValid())
// @ requires for each k, b in led.balances: countOf(led.owners, any(address(k))) == 0 ==> b == nil
// @ requires for each k, b in led.balances: countOf(led.owners, any(address(k))) > 0 ==> b == any(int64(countOf(led.owners, any(address(k)))))
// @ requires for each k, a in led.tokenApprovals: a == nil || (a == any(a.(address)) && stored(led.owners, k) != nil)
// @ requires for each k, b in led.operatorApprovals: b == nil || b == any(true)
// @ ensures  result == nil ==> old(stored(led.owners, string(tid))) == any(from) && from != to && to.IsValid() &&
// @ (spender == from || old(stored(led.tokenApprovals, string(tid))) == any(spender) ||
// @ old(stored(led.operatorApprovals, operatorKey(from, spender))) == any(true))
func (led *PrivateLedger) TransferFrom(spender, from, to address, tid TokenID) error {
	if !led.isApprovedOrOwner(spender, tid) {
		return ErrCallerIsNotOwnerOrApproved
	}

	return led.transfer(from, to, tid)
}

// caller must own tid or be an approved operator of the owner.
// EIP-721: approving the zero address clears (revokes) any single-token approval.
// @ requires reads(led.token) && reads(led.token.id)
// @ ensures  reads(led.token) && reads(led.token.id)
// @ requires reads(led.tokenApprovals) && owns(MapTree(led.tokenApprovals)) && reads(led.owners) && reads(MapTree(led.owners)) && reads(led.operatorApprovals) && reads(MapTree(led.operatorApprovals))
// @ ensures  reads(led.tokenApprovals) && owns(MapTree(led.tokenApprovals)) && reads(led.owners) && reads(MapTree(led.owners)) && reads(led.operatorApprovals) && reads(MapTree(led.operatorApprovals))
// @ requires for each k, o in led.owners: o == nil || (o == any(o.(address)) && o.(address).IsValid())
// @ requires for each k, b in led.operatorApprovals: b == nil || b == any(true)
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

// @ requires reads(led.operatorApprovals) && owns(MapTree(led.operatorApprovals))
// @ ensures  reads(led.operatorApprovals) && owns(MapTree(led.operatorApprovals))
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

// @ requires reads(led.token) && reads(led.token.id)
// @ ensures  reads(led.token) && reads(led.token.id)
// @ requires ownsAll(led.extensions)
// @ ensures  ownsAll(led.extensions)
// @ requires reads(led.owners, 1/4) && owns(MapTree(led.owners)) && reads(led.balances, 1/4) && owns(MapTree(led.balances)) && reads(led.tokenApprovals, 1/4) && owns(MapTree(led.tokenApprovals))
// @ ensures  reads(led.owners, 1/4) && owns(MapTree(led.owners)) && reads(led.balances, 1/4) && owns(MapTree(led.balances)) && reads(led.tokenApprovals, 1/4) && owns(MapTree(led.tokenApprovals))
// @ requires for each k, o in led.owners: o == nil || (o == any(o.(address)) && o.(address).IsValid())
// @ requires for each k, b in led.balances: countOf(led.owners, any(address(k))) == 0 ==> b == nil
// @ requires for each k, b in led.balances: countOf(led.owners, any(address(k))) > 0 ==> b == any(int64(countOf(led.owners, any(address(k)))))
// @ ensures  result == nil ==> old(stored(led.owners, string(tid))) == any(from) && from != to && to.IsValid()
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
	// @ invariant reads(led.owners, 1/4) && owns(MapTree(led.owners)) && reads(led.balances, 1/4) && owns(MapTree(led.balances)) && reads(led.tokenApprovals, 1/4) && owns(MapTree(led.tokenApprovals))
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

// CallerTeller resolves the acting account at each write as rlm.Previous() —
// the realm that crossed into the realm holding the teller.
//
// SECURITY: this accessor hangs off *PrivateLedger, not *Token, and that is
// load-bearing. A frame-relative teller acts as whoever crossed into its
// holder, so it is only meaningful inside the token's own realm, where the
// wrappers act for a caller who knowingly invoked the collection. Anywhere
// else it is a confused deputy: a realm a user merely calls could move that
// user's tokens. The *Token pointer is published — exported vars, the
// collection facade, grc721reg — while the ledger is not, since NewToken hands
// it to the creating realm and nowhere else. So a foreign realm cannot mint
// one.
//
// Construction privacy alone is not enough: a realm may legally build a teller
// and then export the VALUE. The write methods therefore also verify that the
// invoking realm is the token's own (see guardHome), which leaves a leaked
// teller inert everywhere but home.
// @ requires reads(led.token)
// @ ensures  reads(led.token)
func (led *PrivateLedger) CallerTeller() Teller {
	if led == nil {
		panic("Ledger cannot be nil")
	}

	return &fnTeller{
		accountFn: func(_ int, rlm realm) address {
			return rlm.Previous().Address()
		},
		homeGuard: true,
		Token:     led.token,
	}
}

// Write methods return ErrReadonly.
func (tok *Token) ReadonlyTeller() Teller {
	if tok == nil {
		panic("Token cannot be nil")
	}

	return &fnTeller{
		accountFn: nil,
		Token:     tok,
	}
}

// Permanently acts as the calling realm (verified via IsCurrent).
func (tok *Token) RealmTeller(_ int, rlm realm) Teller {
	if tok == nil {
		panic("Token cannot be nil")
	}

	if !rlm.IsCurrent() {
		panic(ErrSpoofedRealm)
	}

	caller := rlm.Address()

	return &fnTeller{
		accountFn: func(_ int, _ realm) address {
			return caller
		},
		Token: tok,
	}
}

// Like RealmTeller but acts as a sub-account derived from slug.
func (tok *Token) RealmSubTeller(_ int, rlm realm, slug string) Teller {
	if tok == nil {
		panic("Token cannot be nil")
	}

	if !rlm.IsCurrent() {
		panic(ErrSpoofedRealm)
	}

	account := accountSlugAddr(rlm.Address(), slug)

	return &fnTeller{
		accountFn: func(_ int, _ realm) address {
			return account
		},
		Token: tok,
	}
}

// Admin-grade: issuer-only (holds the PrivateLedger). Panics on invalid addr to close the empty-sentinel hole.
// @ requires reads(led.token)
// @ ensures  reads(led.token)
func (led *PrivateLedger) ImpersonateTeller(addr address) Teller {
	if led == nil {
		panic("Ledger cannot be nil")
	}

	if !addr.IsValid() {
		panic(ErrInvalidAddress)
	}

	return &fnTeller{
		accountFn: func(_ int, _ realm) address {
			return addr
		},
		Token: led.token,
	}
}

// guardHome confines a frame-relative teller to the token's own realm.
// Construction privacy stops a foreign realm from minting one; this stops a
// minted one from travelling, which is what happens when a realm legally builds
// a teller and then exports the value.
//
// The check is on the invoking realm's path alone — deliberately NOT on whether
// the resolved actor is an end user. Keying on the actor only blocks the case
// where the debited party is the signing user, and leaves two doors open: a
// realm can be charged by a realm it calls, and TransferFrom resolves the
// *spender* from the frame, so a realm reached from an honest hub spends that
// hub's approvals against any owner who granted one. Both are the same defect
// as the original one level up — frame-relative resolution means whoever you
// call can act as you — and neither is reachable once the teller only works at
// home.
//
// The host is compared after stripping any ":subpath" synthesized by realm.Sub,
// so the token's own sub-realms are not falsely rejected.
//
// A foreign realm that needs to move a user's tokens uses the ordinary route:
// the owner Approves it, and it spends as itself through RealmTeller, which is
// eagerly bound to its own address and approval-gated.
//
// The leading int keeps this a plain method.
// @ requires reads(ft.homeGuard, 1/4) && reads(ft.Token, 1/4) && reads(ft.Token.origRealm, 1/4)
// @ ensures  reads(ft.homeGuard, 1/4) && reads(ft.Token, 1/4) && reads(ft.Token.origRealm, 1/4)
// @ ensures  !ft.homeGuard ==> result == nil
// @ ensures  result == nil || result == ErrForeignCallerTeller
func (ft *fnTeller) guardHome(_ int, rlm realm) error {
	if !ft.homeGuard {
		return nil
	}

	host, _, _ := chain.SplitPkgSubPath(rlm.PkgPath())
	if host != ft.Token.origRealm {
		return ErrForeignCallerTeller
	}

	return nil
}

// @ requires reads(ft.accountFn) && reads(ft.homeGuard) && reads(ft.Token) && reads(ft.Token.origRealm) && reads(ft.Token.ledger)
// @ ensures  reads(ft.accountFn) && reads(ft.homeGuard) && reads(ft.Token) && reads(ft.Token.origRealm) && reads(ft.Token.ledger)
// @ requires reads(ft.Token.ledger.token) && reads(ft.Token.ledger.token.id)
// @ ensures  reads(ft.Token.ledger.token) && reads(ft.Token.ledger.token.id)
// @ requires reads(ft.Token.ledger.tokenApprovals) && owns(MapTree(ft.Token.ledger.tokenApprovals)) && reads(ft.Token.ledger.owners) && reads(MapTree(ft.Token.ledger.owners)) && reads(ft.Token.ledger.operatorApprovals) && reads(MapTree(ft.Token.ledger.operatorApprovals))
// @ ensures  reads(ft.Token.ledger.tokenApprovals) && owns(MapTree(ft.Token.ledger.tokenApprovals)) && reads(ft.Token.ledger.owners) && reads(MapTree(ft.Token.ledger.owners)) && reads(ft.Token.ledger.operatorApprovals) && reads(MapTree(ft.Token.ledger.operatorApprovals))
// @ requires for each k, o in ft.Token.ledger.owners: o == nil || (o == any(o.(address)) && o.(address).IsValid())
// @ requires for each k, b in ft.Token.ledger.operatorApprovals: b == nil || b == any(true)
// @ ensures  old(ft.accountFn) == nil ==> result == ErrReadonly && unchanged(stored(ft.Token.ledger.tokenApprovals, string(tid)))
func (ft *fnTeller) Approve(_ int, rlm realm, to address, tid TokenID) error {
	if ft.accountFn == nil {
		return ErrReadonly
	}

	if !rlm.IsCurrent() {
		return ErrSpoofedRealm
	}

	if err := ft.guardHome(0, rlm); err != nil {
		return err
	}

	caller := ft.accountFn(0, rlm)

	return ft.Token.ledger.Approve(caller, to, tid)
}

// @ requires reads(ft.accountFn) && reads(ft.homeGuard) && reads(ft.Token) && reads(ft.Token.origRealm) && reads(ft.Token.ledger)
// @ ensures  reads(ft.accountFn) && reads(ft.homeGuard) && reads(ft.Token) && reads(ft.Token.origRealm) && reads(ft.Token.ledger)
// @ requires reads(ft.Token.ledger.token) && reads(ft.Token.ledger.token.id)
// @ ensures  reads(ft.Token.ledger.token) && reads(ft.Token.ledger.token.id)
// @ requires reads(ft.Token.ledger.operatorApprovals) && owns(MapTree(ft.Token.ledger.operatorApprovals))
// @ ensures  reads(ft.Token.ledger.operatorApprovals) && owns(MapTree(ft.Token.ledger.operatorApprovals))
// @ ensures  old(ft.accountFn) == nil ==> result == ErrReadonly
// @ ensures  for each k, b in ft.Token.ledger.operatorApprovals where old(ft.accountFn) == nil: same(b, old(b))
func (ft *fnTeller) SetApprovalForAll(_ int, rlm realm, operator address, approved bool) error {
	if ft.accountFn == nil {
		return ErrReadonly
	}

	if !rlm.IsCurrent() {
		return ErrSpoofedRealm
	}

	if err := ft.guardHome(0, rlm); err != nil {
		return err
	}

	caller := ft.accountFn(0, rlm)

	return ft.Token.ledger.SetApprovalForAll(caller, operator, approved)
}

// @ requires reads(ft.accountFn) && reads(ft.homeGuard) && reads(ft.Token) && reads(ft.Token.origRealm) && reads(ft.Token.ledger)
// @ ensures  reads(ft.accountFn) && reads(ft.homeGuard) && reads(ft.Token) && reads(ft.Token.origRealm) && reads(ft.Token.ledger)
// @ requires reads(ft.Token.ledger.token) && reads(ft.Token.ledger.token.id)
// @ ensures  reads(ft.Token.ledger.token) && reads(ft.Token.ledger.token.id)
// @ requires ownsAll(ft.Token.ledger.extensions)
// @ ensures  ownsAll(ft.Token.ledger.extensions)
// @ requires reads(ft.Token.ledger.owners) && owns(MapTree(ft.Token.ledger.owners)) && reads(ft.Token.ledger.balances) && owns(MapTree(ft.Token.ledger.balances)) && reads(ft.Token.ledger.tokenApprovals) && owns(MapTree(ft.Token.ledger.tokenApprovals)) && reads(ft.Token.ledger.operatorApprovals) && reads(MapTree(ft.Token.ledger.operatorApprovals))
// @ ensures  reads(ft.Token.ledger.owners) && owns(MapTree(ft.Token.ledger.owners)) && reads(ft.Token.ledger.balances) && owns(MapTree(ft.Token.ledger.balances)) && reads(ft.Token.ledger.tokenApprovals) && owns(MapTree(ft.Token.ledger.tokenApprovals)) && reads(ft.Token.ledger.operatorApprovals) && reads(MapTree(ft.Token.ledger.operatorApprovals))
// @ requires for each k, o in ft.Token.ledger.owners: o == nil || (o == any(o.(address)) && o.(address).IsValid())
// @ requires for each k, b in ft.Token.ledger.balances: countOf(ft.Token.ledger.owners, any(address(k))) == 0 ==> b == nil
// @ requires for each k, b in ft.Token.ledger.balances: countOf(ft.Token.ledger.owners, any(address(k))) > 0 ==> b == any(int64(countOf(ft.Token.ledger.owners, any(address(k)))))
// @ requires for each k, a in ft.Token.ledger.tokenApprovals: a == nil || (a == any(a.(address)) && stored(ft.Token.ledger.owners, k) != nil)
// @ requires for each k, b in ft.Token.ledger.operatorApprovals: b == nil || b == any(true)
// @ ensures  old(ft.accountFn) == nil ==> result == ErrReadonly && unchanged(stored(ft.Token.ledger.owners, string(tid)))
func (ft *fnTeller) TransferFrom(_ int, rlm realm, from, to address, tid TokenID) error {
	if ft.accountFn == nil {
		return ErrReadonly
	}

	if !rlm.IsCurrent() {
		return ErrSpoofedRealm
	}

	if err := ft.guardHome(0, rlm); err != nil {
		return err
	}

	spender := ft.accountFn(0, rlm)

	return ft.Token.ledger.TransferFrom(spender, from, to, tid)
}

// @ ensures  slug == "" ==> result == addr
func accountSlugAddr(addr address, slug string) address {
	if slug == "" {
		return addr
	}

	key := addr.String() + "/" + slug

	return chain.PackageAddress(key)
}
