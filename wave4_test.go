package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWave4AvlSetReplacesImpliedLedger(t *testing.T) {
	dir := t.TempDir()
	src := `package w4set

import "gno.land/p/nt/avl/v0"

type Set struct {
	t *avl.Tree
}

func (s *Set) Add(k string) {
	s.t.Set(k, struct{}{})
}

func (s *Set) Has(k string) bool {
	return s.t.Has(k)
}
`
	spec := `package w4set

// @ use "avl/set"

// @ requires s != nil && reads(s.t, 1/4) && owns(SetTree(s.t))
// @ ensures  reads(s.t, 1/4) && owns(SetTree(s.t)) && inSet(s.t, k)
func (s *Set) Add(k string)

// @ requires s != nil && reads(s.t, 1/4) && reads(SetTree(s.t), 1/4)
// @ ensures  reads(s.t, 1/4) && reads(SetTree(s.t), 1/4) && result == inSet(s.t, k)
func (s *Set) Has(k string) bool
`
	srcPath := filepath.Join(dir, "set.gno")
	specPath := filepath.Join(dir, "set.spec.gno")
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(specPath, []byte(spec), 0o644); err != nil {
		t.Fatal(err)
	}
	orig := sidecarSpecFlag
	sidecarSpecFlag = specPath
	defer func() { sidecarSpecFlag = orig }()

	vpr, tr, err := translatePackage([]string{srcPath}, false)
	if err != nil {
		t.Fatalf("translatePackage failed: %v", err)
	}
	if len(tr.errs) > 0 {
		t.Fatalf("unexpected translation errors: %v", tr.errs)
	}
	if !strings.Contains(vpr, "predicate SetTree(") {
		t.Fatalf("expected SetTree predicate from avl/set module")
	}
	if strings.Contains(vpr, "predicate Tree(") {
		t.Fatalf("expected avl/set to replace implied avl/ledger Tree predicate")
	}
}

func TestWave4SidecarSlotAndKeywordMethod(t *testing.T) {
	dir := t.TempDir()
	src := `package w4slot

type box struct {
	fn func(int) int
}

func makeBox() *box {
	return &box{
		fn: func(x int) int { return x + 1 },
	}
}

func (b *box) Set(x int) int {
	return b.fn(x)
}
`
	spec := `package w4slot

/*@
contract Step(x int) int
  requires x >= 0
  ensures  result == x + 1
@*/

type box struct {
	// @ slot Step
	fn func(int) int
}

// @ ensures result != nil && acc(result.fn)
func makeBox() *box

// @ requires b != nil && acc(b.fn, 1/2) && b.fn != nil && x >= 0
// @ ensures  acc(b.fn, 1/2) && result == x + 1
func (b *box) Set(x int) int
`
	srcPath := filepath.Join(dir, "box.gno")
	specPath := filepath.Join(dir, "box.spec.gno")
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(specPath, []byte(spec), 0o644); err != nil {
		t.Fatal(err)
	}
	orig := sidecarSpecFlag
	sidecarSpecFlag = specPath
	defer func() { sidecarSpecFlag = orig }()

	vpr, tr, err := translatePackage([]string{srcPath}, false)
	if err != nil {
		t.Fatalf("translatePackage failed: %v", err)
	}
	if len(tr.errs) > 0 {
		t.Fatalf("unexpected translation errors: %v", tr.errs)
	}
	if !strings.Contains(vpr, "Step_call(") {
		t.Fatalf("expected sidecar slot Step_call in generated Viper:\n%s", vpr)
	}
	if !strings.Contains(vpr, "method box_Set_g(") || !strings.Contains(vpr, "ClosureEnv(b.box_fn))) && res0 == x + 1") {
		t.Fatalf("expected sidecar contract attached to keyword-escaped box_Set_g:\n%s", vpr)
	}
}

func TestWave4ZeroValueAvlTreeFieldUsesNewTree(t *testing.T) {
	dir := t.TempDir()
	src := `package w4avlzero

// @ use "avl/ledger"

import "gno.land/p/nt/avl/v0"

type Ledger struct {
	bals avl.Tree
}

// @ ensures result != nil && acc(result.bals) && acc(Tree(result.bals)) && sum(result.bals) == 0
func NewLedger() *Ledger {
	return &Ledger{}
}

// @ requires l != nil && reads(l.bals, 1/4) && reads(Tree(l.bals), 1/4)
// @ ensures  reads(l.bals, 1/4) && reads(Tree(l.bals), 1/4)
func (l *Ledger) Size() int {
	return l.bals.Size()
}
`
	srcPath := filepath.Join(dir, "ledger.gno")
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, tr, err := translatePackage([]string{srcPath}, false)
	if err != nil {
		t.Fatalf("translatePackage failed: %v", err)
	}
	if len(tr.errs) > 0 {
		t.Fatalf("unexpected translation errors: %v", tr.errs)
	}
	if !strings.Contains(vpr, ":= avl_NewTree()") {
		t.Fatalf("expected zero-value avl.Tree field to initialize via avl_NewTree():\n%s", vpr)
	}
}

func TestWave4OwnedSliceChecksHeader(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "gnomod.toml"), []byte("module = \"gno.land/r/test/w4owned\"\ngno = \"0.9\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	src := `package w4owned

// @ requires owned(bz) && ownsAll(bz) && len(bz) >= 1 && len(bz) <= cap(bz)
// @ ensures  ownsAll(bz)
func WriteFirst(bz []byte) {
	bz[0] = 1
}
`
	srcPath := filepath.Join(dir, "owned.gno")
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, tr, err := translatePackage([]string{srcPath}, false)
	if err != nil {
		t.Fatalf("translatePackage failed: %v", err)
	}
	if len(tr.errs) > 0 {
		t.Fatalf("unexpected translation errors: %v", tr.errs)
	}
	if !strings.Contains(vpr, "requires rlm(bz) == 1") {
		t.Fatalf("expected owned(bz) to emit rlm(bz) == 1 (header Ref, matching T108):\n%s", vpr)
	}
	if strings.Contains(vpr, "rlm(bz.slice_arr)") {
		t.Fatalf("unexpected pre-T108 rlm(bz.slice_arr) in generated Viper:\n%s", vpr)
	}
}
