package main

// A caller may hand an entry a part of a value that the package keeps: A[:] of
// an exported array, &X.N of a struct. The translation holds such a value whole,
// not as places, so what the entry writes to the one never shows in the other.

import (
	"go/types"
	"slices"
	"strings"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

// sharing is what a value of some type brings along.
type sharing struct {
	ptrs, lists    []types.Type // what its pointers and lists lead to
	maps           []types.Type // its maps
	places, arrays []types.Type // values inside it that & can name, element types of arrays that can be cut
	unknown        bool         // an interface or function value may bring anything
	seen           [3][]types.Type
}

// How a value is held: as a copy, behind a pointer, or inside another value or
// a variable.
const (
	asCopy = iota
	asWhole
	asPart
)

func (s *sharing) add(t types.Type, how int) {
	if isRealmType(t) {
		return // no place inside it has a name
	}
	for _, o := range s.seen[how] {
		if types.Identical(o, t) {
			return
		}
	}
	s.seen[how] = append(s.seen[how], t)
	if how == asPart {
		s.places = append(s.places, t)
	}
	inner := asPart
	if how == asCopy {
		inner = asCopy
	}
	switch u := t.Underlying().(type) {
	case *types.Pointer:
		s.ptrs = append(s.ptrs, u.Elem())
		s.add(u.Elem(), asWhole)
	case *types.Slice:
		s.lists = append(s.lists, u.Elem())
		s.add(u.Elem(), asPart)
	case *types.Map:
		s.maps = append(s.maps, u)
		s.add(u.Key(), asCopy)
		s.add(u.Elem(), asCopy)
	case *types.Array:
		if how != asCopy {
			s.arrays = append(s.arrays, u.Elem())
		}
		s.add(u.Elem(), inner)
	case *types.Struct:
		for i := range u.NumFields() {
			s.add(u.Field(i).Type(), inner)
		}
	case *types.Interface, *types.Signature:
		s.unknown = true
	}
}

// meets: one place may be seen through a pointer or list of s and as a part of
// a value of o, or the other way round.
func (s *sharing) meets(o *sharing) bool {
	return s.unknown || o.unknown ||
		sameIn(s.ptrs, o.places) || sameIn(s.lists, o.arrays) || sameIn(o.ptrs, s.places) || sameIn(o.lists, s.arrays)
}

// leadsWith: s and o may lead to one object, or meet.
func (s *sharing) leadsWith(o *sharing) bool {
	return s.meets(o) || sameIn(s.ptrs, o.ptrs) || sameIn(s.lists, o.lists) || sameIn(s.maps, o.maps)
}

// sameIn: a type of as is one of bs, whatever their names.
func sameIn(as, bs []types.Type) bool {
	for _, a := range as {
		for _, b := range bs {
			if types.Identical(a.Underlying(), b.Underlying()) {
				return true
			}
		}
	}
	return false
}

// mayBePart: what a value of type typ leads to may be a part of a value in the
// package's variables or in a parameter of sig.
func (t *translator) mayBePart(typ types.Type, sig *types.Signature) bool {
	if t.ti == nil || t.ti.pkg == nil {
		return true
	}
	var own, rest sharing
	own.add(typ, asCopy)
	if len(own.ptrs)+len(own.lists) == 0 && !own.unknown {
		return false
	}
	for _, name := range t.ti.pkg.Scope().Names() {
		if g, ok := t.ti.pkg.Scope().Lookup(name).(*types.Var); ok {
			rest.add(g.Type(), asPart)
		}
	}
	if sig.Recv() != nil {
		rest.add(sig.Recv().Type(), asCopy)
	}
	for i := range sig.Params().Len() {
		rest.add(sig.Params().At(i).Type(), asCopy)
	}
	return own.meets(&rest)
}

// keptParts are the package variables that contract asks tickets through, and
// that hold what outsiders gave and may be such a part.
func (t *translator) keptParts(contract []string, sig *types.Signature) []string {
	if t.ti == nil || t.ti.pkg == nil {
		return nil
	}
	asked := slices.DeleteFunc(slices.Clone(contract), func(c string) bool {
		_, req := cutSpecKW(c, "requires")
		_, both := cutSpecKW(c, "preserves")
		return !req && !both
	})
	var kept []string
	for _, name := range t.ti.pkg.Scope().Names() {
		g, ok := t.ti.pkg.Scope().Lookup(name).(*types.Var)
		if !ok || !refType(g.Type()) || paramNamed(sig, name) || !authorNames(asked, name) || !t.mayBePart(g.Type(), sig) {
			continue
		}
		if t.pt == nil || slices.ContainsFunc(t.pt.leadTo(t.pt.objectsAt(name)), isExt) {
			kept = append(kept, name)
		}
	}
	return kept
}

// silentPremise adds to F's separation premise the parameters the tool itself
// gave a ticket for, by the contract as it is written out.
func (t *translator) silentPremise(fd *gnolang.FuncDecl, contract []string, sc *specScope) {
	who, sig := gnoDisplayName(fd), t.signatureOf(fd)
	if t.safety || !exported(who) || sig == nil {
		return
	}
	asked := slices.DeleteFunc(slices.Clone(contract), func(c string) bool {
		_, req := cutSpecKW(strings.TrimSpace(c), "requires")
		return !req
	})
	const head = "separation: "
	tail := " assumed disjoint from package state and from the other permissions of " + who
	at := slices.IndexFunc(t.premises, func(p string) bool { return strings.HasPrefix(p, head) && strings.HasSuffix(p, tail) })
	var told []string
	if at >= 0 {
		told = strings.Split(strings.TrimSuffix(strings.TrimPrefix(t.premises[at], head), tail), ", ")
	}
	split := t.heldParams(fd) // proved both for the tree's own object and for another
	var held []string
	note := func(v *types.Var) {
		if v.Name() == "" || v.Name() == "_" {
			return
		}
		if !slices.Contains(told, v.Name()) && len(split) == 1 && split[0].gno == v.Name() && paramCount(sig) == 1 {
			return
		}
		name := ident(v.Name())
		if r := sc.renamed[v.Name()]; r != "" {
			name = r
		}
		if slices.Contains(told, v.Name()) || authorNames(asked, name) && t.mayBePart(v.Type(), sig) {
			held = append(held, v.Name())
		}
	}
	if sig.Recv() != nil {
		note(sig.Recv())
	}
	for i := range sig.Params().Len() {
		note(sig.Params().At(i))
	}
	if len(held) == len(told) {
		return
	}
	premise := head + strings.Join(held, ", ") + tail
	if at >= 0 {
		t.premises[at] = premise
	} else {
		t.premises = append(t.premises, premise)
	}
}

func paramCount(sig *types.Signature) int {
	if sig.Recv() != nil {
		return sig.Params().Len() + 1
	}
	return sig.Params().Len()
}

func paramNamed(sig *types.Signature, name string) bool {
	if sig.Recv() != nil && sig.Recv().Name() == name {
		return true
	}
	for i := range sig.Params().Len() {
		if sig.Params().At(i).Name() == name {
			return true
		}
	}
	return false
}
