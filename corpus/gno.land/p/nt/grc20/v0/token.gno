package grc20

// The read side of p/nt/grc20/v0 (token.gno and types.gno), verbatim but for
// `// @` lines: what a Token's getters return is the ledger's state, a balance
// or an allowance is never below zero, and the name and symbol checks.

import (
	"gno.land/p/nt/avl/v0"
)

type Token struct {
	// Identifier precomputed in NewToken to make ID() a cheap field read.
	id string
	// Name of the token (e.g., "Dummy Token").
	name string
	// Symbol of the token (e.g., "DUMMY").
	symbol string
	// Number of decimal places used for the token's precision.
	decimals int
	// Pointer to the PrivateLedger that manages balances and allowances.
	ledger *PrivateLedger
	// origRealm is the PkgPath of the realm that created the token, captured
	// unforgeably in NewToken. A frame-relative teller only works there.
	origRealm string
}

type PrivateLedger struct {
	// Total supply of the token managed by this ledger.
	totalSupply int64
	// chain.Address -> int64
	balances avl.Tree
	// owner.(chain.Address)+":"+spender.(chain.Address)) -> int64
	allowances avl.Tree
	// Pointer to the associated Token struct
	token *Token
}

const (
	MaxNameLen   = 64
	MaxSymbolLen = 11
	MaxDecimals  = 18
)

// @ use "avl/ledger"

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
