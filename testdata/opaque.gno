// A tree that holds a pointer into another package: `grc20.Token` has no
// specification module here, so it is held OPAQUE. The tree's permission
// carries nothing for its fields; identity (obj, has, keyOf) is all the
// model says, and a method call through one is a fresh unknown.
package opaque

import (
	"gno.land/p/nt/avl/v0"
	"gno.land/p/nt/grc20/v0"
)

// @ use "avl/objects" grc20.Token

// @ invariant forall k string :: {obj(tokens, k)} has(tokens, k) ==> obj(tokens, k) != nil

var tokens avl.Tree

// Register stores a token under key. The token must not already be held:
// the tree's keyOf inverse is what excludes one pointer under two keys.
// @ requires !(has(tokens, keyOf(tokens, tok)) && obj(tokens, keyOf(tokens, tok)) == tok)
func Register(key string, tok *grc20.Token) {
	if tok == nil {
		panic("opaque: nil token")
	}
	tokens.Set(key, tok)
}

// Lookup returns the token under key, or nil.
func Lookup(key string) *grc20.Token {
	tok := tokens.Get(key)
	if tok == nil {
		return nil
	}
	return tok.(*grc20.Token)
}

// Name reads a name through the opaque pointer: a dynamic call with no
// contract, so its result is a fresh unknown and nothing about the token's
// state is assumed.
func Name(key string) string {
	tok := Lookup(key)
	if tok == nil {
		return ""
	}
	return tok.GetName()
}

// Supply reads a total through the opaque pointer, the same call.
func Supply(key string) int64 {
	tok := Lookup(key)
	if tok == nil {
		return 0
	}
	return tok.TotalSupply()
}

func Has(key string) bool { return tokens.Has(key) }

func Size() int { return tokens.Size() }
