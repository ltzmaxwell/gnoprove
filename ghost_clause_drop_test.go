package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A ghost declaration with a clause that does not translate is refused whole:
// kept without a ticket clause, an assumed Set wrote nothing and 1 == 2 proved.
func TestGhostClauseFailureRefusesDeclaration(t *testing.T) {
	got, refs := translateSrc(t, `package drop

import "gno.land/p/nt/avl/v0"

/*@
predicate Bag(t *avl.Tree)

assume func (t *avl.Tree) Set(key string, value any) bool
  requires acc(Bag(t)) && bool(key)
  ensures  acc(Bag(t))
@*/

var tr avl.Tree

func Put() { tr.Set("a", 1) }
`)
	if !strings.Contains(strings.Join(refs, "\n"), clauseDropped) {
		t.Fatalf("declaration kept without its clause; refusals:\n%s", strings.Join(refs, "\n"))
	}
	if strings.Contains(got, "ensures acc(Bag(t))") {
		t.Fatalf("refused declaration still emitted:\n%s", got)
	}
}

// A sibling file's type must not turn a library bundle's name into a
// conversion: zrealm_ref8's `type Tree` dropped every acc(Tree(t)).
func TestPredicateNameBeatsSiblingType(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.gno")
	b := filepath.Join(dir, "b.gno")
	os.WriteFile(a, []byte("package p\n\ntype Tree struct{ n int }\n"), 0o644)
	os.WriteFile(b, []byte(`package p

import "gno.land/p/nt/avl/v0"

var tr avl.Tree

func Put() { tr.Set("a", int64(1)) }
`), 0o644)
	_, tr, err := translatePackage([]string{a, b}, false)
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	for _, r := range tr.refusals() {
		if strings.Contains(r, "conversion Tree(") {
			t.Fatalf("bundle read as a conversion: %s", r)
		}
	}
}

// old(e) where e reads no state is e itself, so "it changed" cannot hold.
func TestOldOfStateFreeIsRefused(t *testing.T) {
	_, refs := translateSrc(t, `package q

/*@
pure func count(id int) int
  ensures result >= 0
@*/

// @ ensures count(id) == old(count(id)) + 1
func Bump(id int) {}
`)
	if !strings.Contains(strings.Join(refs, "\n"), "reads no state") {
		t.Fatalf("old() of a state-free call accepted; refusals:\n%s", strings.Join(refs, "\n"))
	}
}
