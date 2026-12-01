// Broken twin: grc721.gno with OwnerOf's body replaced by panic("unreachable").
// The `// @ nopanic` on OwnerOf must fail at that panic.
package grc721

// The read side of p/nt/grc721/v0 (token.gno and types.gno), verbatim but
// for `// @` lines. This is an excerpt: the three getters the page claims
// (OwnerOf, GetApproved, IsApprovedForAll) and the ledger reads they use;
// Mint/Burn/Transfer/Approve are not included (see README, "Not proved here").
// Left out: RenderHome, NewToken, names/symbol checks, BalanceOf, TotalSupply.

import (
	"errors"

	"gno.land/p/nt/avl/v0"
)

type TokenID string

// @ ensures result == string(t)
// @ nopanic
func (t TokenID) String() string { return string(t) }

type Token struct {
	id     string // origRealm + "." + symbol + "." + id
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
}

var (
	ErrInvalidTokenId     = errors.New("invalid token id")
	ErrTokenIdNotApproved = errors.New("token id not approved for anyone")
)

var zeroAddress = address("")

// @ use "avl/map" PrivateLedger

// @ requires reads(tok.ledger) && reads(tok.ledger.owners) && reads(MapTree(tok.ledger.owners))
// @ ensures  reads(tok.ledger) && reads(tok.ledger.owners) && reads(MapTree(tok.ledger.owners))
// @ requires for each k, o in tok.ledger.owners: o == nil || (o == any(o.(address)) && o.(address).IsValid())
// @ ensures  stored(tok.ledger.owners, string(tid)) == nil ==> result == zeroAddress && result2 == ErrInvalidTokenId
// @ ensures  stored(tok.ledger.owners, string(tid)) != nil ==> result2 == nil && stored(tok.ledger.owners, string(tid)) == any(result)
// @ nopanic
func (tok *Token) OwnerOf(tid TokenID) (address, error) { panic("unreachable") }

// EIP-721: getApproved throws for a token that is not a valid NFT, so a missing
// token is ErrInvalidTokenId and a live but unapproved one is ErrTokenIdNotApproved.
// @ requires reads(tok.ledger) && reads(tok.ledger.owners) && reads(MapTree(tok.ledger.owners)) && reads(tok.ledger.tokenApprovals) && reads(MapTree(tok.ledger.tokenApprovals))
// @ ensures  reads(tok.ledger) && reads(tok.ledger.owners) && reads(MapTree(tok.ledger.owners)) && reads(tok.ledger.tokenApprovals) && reads(MapTree(tok.ledger.tokenApprovals))
// @ requires for each k, a in tok.ledger.tokenApprovals: a == nil || (a == any(a.(address)) && stored(tok.ledger.owners, k) != nil)
// @ ensures  result2 == nil ==> stored(tok.ledger.owners, string(tid)) != nil && stored(tok.ledger.tokenApprovals, string(tid)) == any(result)
// @ ensures  stored(tok.ledger.owners, string(tid)) != nil && stored(tok.ledger.tokenApprovals, string(tid)) != nil ==> result2 == nil && stored(tok.ledger.tokenApprovals, string(tid)) == any(result)
// @ ensures  stored(tok.ledger.owners, string(tid)) == nil ==> result == zeroAddress && result2 == ErrInvalidTokenId
// @ ensures  stored(tok.ledger.owners, string(tid)) != nil && stored(tok.ledger.tokenApprovals, string(tid)) == nil ==> result == zeroAddress && result2 == ErrTokenIdNotApproved
// @ nopanic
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
// @ nopanic
func (tok *Token) IsApprovedForAll(owner, operator address) bool {
	return tok.ledger.isApprovedForAll(owner, operator)
}

// @ requires reads(led.owners, 1/8) && reads(MapTree(led.owners), 3/8)
// @ ensures  reads(led.owners, 1/8) && reads(MapTree(led.owners), 3/8)
// @ requires for each k, o in led.owners: o == nil || (o == any(o.(address)) && o.(address).IsValid())
// @ ensures  stored(led.owners, string(tid)) == nil ==> result == zeroAddress && result2 == ErrInvalidTokenId
// @ ensures  stored(led.owners, string(tid)) != nil ==> result2 == nil && stored(led.owners, string(tid)) == any(result)
// @ nopanic
func (led *PrivateLedger) ownerOf(tid TokenID) (address, error) {
	owner := led.owners.Get(tid.String())
	if owner == nil {
		return zeroAddress, ErrInvalidTokenId
	}

	return owner.(address), nil
}

// @ requires reads(led.operatorApprovals, 1/16) && reads(MapTree(led.operatorApprovals), 5/16)
// @ ensures  reads(led.operatorApprovals, 1/16) && reads(MapTree(led.operatorApprovals), 5/16)
// @ requires for each k, b in led.operatorApprovals: b == nil || b == any(true)
// @ ensures  result == (stored(led.operatorApprovals, operatorKey(owner, operator)) == any(true))
// @ nopanic
func (led *PrivateLedger) isApprovedForAll(owner, operator address) bool {
	approved := led.operatorApprovals.Get(operatorKey(owner, operator))
	if approved == nil {
		return false
	}

	return approved.(bool)
}

// @ requires reads(led.owners, 1/8) && reads(MapTree(led.owners), 3/8)
// @ ensures  reads(led.owners, 1/8) && reads(MapTree(led.owners), 3/8)
// @ ensures  result == (stored(led.owners, string(tid)) != nil)
// @ nopanic
func (led *PrivateLedger) exists(tid TokenID) bool {
	return led.owners.Has(tid.String())
}

// @ pure
// @ nopanic
func operatorKey(owner, operator address) string {
	return owner.String() + ":" + operator.String()
}
