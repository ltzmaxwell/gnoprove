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

// An untranslated function whose contract has a failing clause promises
// nothing: keeping `ensures result > 0` without `requires x > 0` proved
// Pos(-1) > 0.
func TestAssumedContractWithFailedClausePromisesNothing(t *testing.T) {
	got, _ := translateSrc(t, `package d

// @ requires x > 0 && bool("x")
// @ ensures result > 0
func Pos(x int) int {
	return x
}

func Use() int { return Pos(-1) }
`)
	i := strings.Index(got, "method Pos(")
	if i < 0 {
		t.Fatalf("no Pos stub:\n%s", got)
	}
	stub := got[i:]
	if j := strings.Index(stub, "\n\n"); j > 0 {
		stub = stub[:j]
	}
	if strings.Contains(stub, "ensures") {
		t.Fatalf("stub keeps a promise without its precondition:\n%s", stub)
	}
}

// A trusted stub gets the slice bounds a translated contract gets; without
// len <= cap, viewStr(add) in commondao's UpdateCouncil was ill-formed.
func TestAssumedStubGetsSliceBounds(t *testing.T) {
	got, _ := translateSrc(t, `package s

import "x/q"

// @ requires readsAll(add)
// @ ensures  readsAll(add)
// @ ensures  for each k, x in add: x > 0
func Stub(add []int) {
	p := &q.T{}
	h := &q.ArrH{A: [2]*q.T{p, nil}}
	q.SetArrFieldPtr(h)
}
`)
	i := strings.Index(got, "method Stub(")
	if i < 0 || !strings.Contains(got[:i], "its contract below is ASSUMED") {
		t.Fatalf("Stub is not a trusted stub:\n%s", got)
	}
	stub := got[i:]
	if j := strings.Index(stub, "\n\n"); j > 0 {
		stub = stub[:j]
	}
	if !strings.Contains(stub, "ensures add.slice_len >= 0 && add.slice_off >= 0 && add.slice_len <= add.slice_cap") {
		t.Fatalf("stub lacks len <= cap before its view of add:\n%s", stub)
	}
}

// A type invariant's grant is left to an author who spells it owns(result.f):
// granting it again made NewWithAddress's promise impossible (two whole tickets).
func TestTypeInvGrantRespectsOwnsResult(t *testing.T) {
	got, _ := translateSrc(t, `package o

// @ invariant Pair(o): o.b == "" || o.b != "x"
type Pair struct {
	a string
	b string
}

// @ ensures result != nil && owns(result.a)
// @ ensures result.a == s && result.b == ""
func New(s string) *Pair {
	return &Pair{a: s, b: ""}
}
`)
	i := strings.Index(got, "method New(")
	if i < 0 {
		t.Fatalf("no New:\n%s", got)
	}
	m := got[i:]
	if j := strings.Index(m, "\n{"); j > 0 {
		m = m[:j]
	}
	if n := strings.Count(m, "acc(res0.Pair_a"); n != 1 {
		t.Fatalf("acc(res0.Pair_a) granted %d times:\n%s", n, m)
	}
}
