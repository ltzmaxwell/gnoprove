package main

import (
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"strings"
	"testing"
)

// TestNoteHeldRuns: which library functions run a function they were not
// handed as a parameter.
func TestNoteHeldRuns(t *testing.T) {
	const src = `package p

type I interface{ M() }

type R struct {
	f  func()
	fs []func()
	i  I
	n  int
}

func own() {}

func apply(f func()) { f() }

func (r *R) Store(f func())    { r.f = f }
func (r *R) Get() func()       { return r.f }
func (r *R) Runs()             { r.f() }
func (r *R) RunsOne(k int)     { r.fs[k]() }
func (r *R) RunsLocal()        { g := r.f; g() }
func (r *R) RunsMethod()       { r.i.M() }
func (r *R) HandsOn()          { apply(r.f) }
func (r *R) HandsMethod()      { apply(r.i.M) }
func (r *R) Reassigns(f func()) { f = r.f; f() }
func (r *R) Inside()           { func() { r.Runs() }() }
func (r *R) Later()            { defer r.Inside() }
func (r *R) Each(f func())     { f(); apply(f); apply(own); apply(func() {}) }
func (r *R) Count() int        { return len(r.fs) + int(r.n) }
`
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "p.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{}}
	pkg, err := (&types.Config{Importer: importer.Default()}).Check("p", fset, []*ast.File{f}, info)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]bool{}
	noteHeldRuns([]*ast.File{f}, info, out)
	ms := types.NewMethodSet(types.NewPointer(pkg.Scope().Lookup("R").Type()))
	quiet := map[string]bool{"Store": true, "Get": true, "Each": true, "Count": true}
	for i := range ms.Len() {
		fn := ms.At(i).Obj().(*types.Func)
		if got := out[fn.FullName()]; got == quiet[fn.Name()] {
			t.Errorf("%s: runs a held function = %v", fn.Name(), got)
		}
	}
}

// TestLibraryRunsHeldFunc: a router forgets the state when it renders, and
// neither a new router nor a tree does.
func TestLibraryRunsHeldFunc(t *testing.T) {
	for body, want := range map[string]bool{
		"r.Render(\"x\")": true,
		"mux.NewRouter()": false,
		"n.Get(\"x\")":    false,
	} {
		vpr, _ := translateSrc(t, `package p

// @ use "mux/router"
// @ use "avl/map"

import (
	"gno.land/p/nt/avl/v0"
	"gno.land/p/nt/mux/v0"
)

func F(r *mux.Router, n *avl.Tree) { `+body+` }
`)
		if got := strings.Contains(vpr, "  slot_reentry()\n"); got != want {
			t.Errorf("%s: runs outside code = %v, want %v", body, got, want)
		}
	}
}
