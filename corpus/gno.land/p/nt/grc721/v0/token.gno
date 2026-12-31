package grc721

// The read side of p/nt/grc721/v0 (token.gno and types.gno), verbatim but
// for `// @` lines: each getter returns the ledger's state. BalanceOf is the
// number of ids the address owns, OwnerOf a token's one owner, GetApproved
// its approval; the balance and type facts are the ledger invariants
// (ledger.gno proves them kept), owed here by the caller. Name and symbol
// checks as in grc20. Left out: RenderHome (ufmt) and NewToken.

import (
	"errors"

	"gno.land/p/nt/avl/v0"
)

type TokenID string

// @ ensures result == string(t)
func (t TokenID) String() string { return string(t) }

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
}

var (
	ErrInvalidTokenId             = errors.New("invalid token id")
	ErrInvalidAddress             = errors.New("invalid address")
	ErrTokenIdNotApproved         = errors.New("token id not approved for anyone")
)

// Symbol charset matches grc20reg slug (embedded in Token.ID / events).
const (
	MaxNameLen   = 64
	MaxSymbolLen = 11
)

var zeroAddress = address("")

// @ use "avl/map" PrivateLedger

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

// @ requires reads(tok.ledger) && reads(tok.ledger.balances) && reads(MapTree(tok.ledger.balances))
// @ ensures  reads(tok.ledger) && reads(tok.ledger.balances) && reads(MapTree(tok.ledger.balances))
func (tok *Token) KnownAccounts() int { return tok.ledger.balances.Size() }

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
