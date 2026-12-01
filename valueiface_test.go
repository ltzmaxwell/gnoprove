package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// TestIterCallbackConstantGlobal: a walk over a global the package never
// reassigns names it as the body does; a reassigned one keeps its field.
func TestIterCallbackConstantGlobal(t *testing.T) {
	if here, err := filepath.Abs("valueiface_test.go"); err == nil && gnoRoot(here) != "" {
		t.Setenv("GNOROOT", gnoRoot(here))
	}
	src := `package p

import "gno.land/p/nt/avl/v0"

var tree = avl.NewTree()

func Walk() {
	tree.Iterate("", "", func(k string, v any) bool { return false })
}
`
	got, refused := translateSrc(t, src)
	if len(refused) > 0 {
		t.Fatalf("refused: %v", refused)
	}
	if strings.Contains(got, "globals()") || !strings.Contains(got, "function glob_tree(): Ref") {
		t.Errorf("constant global spelled as a field:\n%s", got)
	}
	got, refused = translateSrc(t, src+"\nfunc Reset() { tree = avl.NewTree() }\n")
	if len(refused) > 0 {
		t.Fatalf("refused: %v", refused)
	}
	if !strings.Contains(got, "requires acc(globals().glob_tree, wildcard)") {
		t.Errorf("reassigned global lost its permission in the callback:\n%s", got)
	}
}

// TestLiteralBoxesInterfaceValue: a struct value stored in an interface
// field, map value or slice element of a literal is boxed.
func TestLiteralBoxesInterfaceValue(t *testing.T) {
	got, refused := translateSrc(t, `package p

type I interface{ M() int }

type S struct{}

func (s S) M() int { return 1 }

type R struct{ H I }

func A() *R           { return &R{H: S{}} }
func B() R            { return R{S{}} }
func C() map[string]I { return map[string]I{"a": S{}} }
func D() []I          { return []I{S{}} }
`)
	if len(refused) > 0 {
		t.Fatalf("refused: %v", refused)
	}
	for _, want := range []string{
		".R_H := box_S(S_v_mk())",
		"R_v_mk(box_S(S_v_mk()))",
		"[Seq(97) := box_S(S_v_mk())]",
		".elem_Ref := box_S(S_v_mk())",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
}

// TestContractNamesConstantGlobal: a contract naming a global nothing
// assigns calls the function the body calls; an assigned one keeps its slot.
func TestContractNamesConstantGlobal(t *testing.T) {
	src := `package p

var limit = 10

// @ ensures res == limit
func Get() (res int) { return limit }
`
	got, refused := translateSrc(t, src)
	if len(refused) > 0 {
		t.Fatalf("refused: %v", refused)
	}
	if !strings.Contains(got, "ensures res == glob_limit()") || strings.Contains(got, "globals()") {
		t.Errorf("contract does not call the constant global:\n%s", got)
	}
	got, refused = translateSrc(t, src+"\nfunc Set(n int) { limit = n }\n")
	if len(refused) > 0 {
		t.Fatalf("refused: %v", refused)
	}
	if !strings.Contains(got, "res == globals().glob_limit") {
		t.Errorf("assigned global lost its slot in the contract:\n%s", got)
	}
}
