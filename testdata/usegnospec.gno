package usegnospec

import (
	"gno.land/p/moul/addrset/v0"
	"gno.land/p/nt/avl/v0"
	"gno.land/p/nt/grc721/v0"
	"gno.land/p/x/valueonly"
)

// A `use` of a Gno import path imports that package's generated spec: its
// exported API, declared where a clause calls one (T190).
// @ use "gno.land/p/moul/addrset/v0"
// @ use "gno.land/p/nt/avl/v0"
// @ use "gno.land/p/nt/grc721/v0"
// @ use "gno.land/p/x/valueonly"

// The ID of a token, read in a clause and called nowhere in a body: the
// generated spec has to declare it.
// @ requires tok != nil
// @ ensures  result == tok.ID()
func tokenID(tok *grc721.Token) string {
	return "x"
}

// A value receiver of a named string type whose package declares it pure
// with `// @ pure`: an explicit contract, a sound pure term.
// @ ensures result == tid.String()
func tokenName(tid valueonly.ID) string {
	return string(tid)
}

// A body call to the method the clause above declares: the clause gets a
// pure term, but the body call is still opaque (noContract) and havocs.
// @ ensures result == tid.String()
func nameBody(tid valueonly.ID) string {
	return tid.String()
}

// A body call to a heap-reading foreign method is opaque too: it forgets
// whatever the receiver reaches, and is never a dropped pure term.
func idBody(tok *grc721.Token) string {
	return tok.ID()
}

// The same call where the body holds the field it can write: the forget has
// to take tok.id, so the claim after the call fails on the VM's new value.
// @ requires acc(tok.id) && tok.id == ""
// @ ensures  acc(tok.id) && tok.id == ""
func idHeld(tok *grc721.Token) string {
	return tok.ID()
}

// A tree read in a clause: the generated spec replaces avl/ledger for this
// package, which declares Get as a method a pure clause cannot call.
// @ requires t != nil
// @ ensures  t.Get("x") == nil
func empty(t *avl.Tree) int {
	return 0
}

// The unexported field of a foreign readonly view, named by a clause.
// @ requires reads(s.tree)
// @ ensures  result.set == s
func view(s *addrset.Set) *addrset.ReadonlySet {
	return s.Readonly()
}

type Pair struct {
	A int
	B string
}

// A struct value written in a clause: its ADT constructor, with the fields
// left out taking their zero.
// @ ensures result == Pair{}
func zeroPair() Pair {
	return Pair{}
}

// @ ensures result == Pair{A: 1}
func onePair() Pair {
	return Pair{A: 1}
}
