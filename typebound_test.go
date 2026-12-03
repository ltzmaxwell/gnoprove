package main

import (
	"os"
	"path/filepath"
	"testing"
)

// TestTypeBoundSuperset: on every -realms fixture and corpus excerpt, every
// own object the flow exposes has a type the type bound reaches.
func TestTypeBoundSuperset(t *testing.T) {
	var runs [][2]string
	dirs, _ := os.ReadDir("testdata/realms")
	for _, d := range dirs {
		fs, _ := filepath.Glob(filepath.Join("testdata/realms", d.Name(), "*.gno"))
		for _, f := range fs {
			runs = append(runs, [2]string{filepath.Join("testdata/realms", d.Name()), f})
		}
	}
	for _, p := range corpusExcerpts() {
		runs = append(runs, [2]string{"", p})
	}
	checked := 0
	for _, r := range runs {
		if r[0] != "" {
			if _, err := loadRealms(r[0]); err != nil {
				continue
			}
		} else {
			realmFiles, realmFileSet = map[string]string{}, map[string]bool{}
		}
		_, tr, err := translatePackage([]string{r[1]}, false)
		if err != nil || tr.pt == nil || tr.tb == nil {
			continue
		}
		checked++
		for o := range tr.pt.exposed {
			typ := tr.pt.objs[o].typ
			if o == extObj || typ == nil {
				continue // ext, and the walker's own pointer and slice cells, have no declared type
			}
			if _, ok := tr.tb.covers(typ); !ok {
				t.Errorf("%s: %s (type %s) is exposed by the flow, not by the type bound", r[1], o, typeKey(typ))
			}
		}
	}
	if checked < 50 {
		t.Errorf("only %d files checked", checked)
	}
}

// typeBoundTranslate translates a small inline package. The directory sits
// inside the tree so imports resolve as on a corpus file.
func typeBoundTranslate(t *testing.T, src string) *translator {
	t.Helper()
	dir, err := os.MkdirTemp(".", "typebound-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	f := filepath.Join(dir, "p.gno")
	if err := os.WriteFile(f, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	_, tr, err := translatePackage([]string{f}, false)
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	if tr.tb == nil {
		t.Fatal("no type bound")
	}
	return tr
}

// typeBoundSrc translates a small inline package and returns its type bound.
func typeBoundSrc(t *testing.T, src string) *typeBound {
	t.Helper()
	return typeBoundTranslate(t, src).tb
}

// assertBoundCovers: every own object the flow exposes has a type the bound
// reaches -- the per-file property TestTypeBoundSuperset checks corpus-wide.
func assertBoundCovers(t *testing.T, tr *translator) {
	t.Helper()
	if tr.pt == nil || tr.tb == nil {
		t.Fatal("no points-to flow or type bound")
	}
	for o := range tr.pt.exposed {
		typ := tr.pt.objs[o].typ
		if o == extObj || typ == nil {
			continue
		}
		if _, ok := tr.tb.covers(typ); !ok {
			t.Errorf("%s (type %s) is exposed by the flow, not by the type bound", o, typeKey(typ))
		}
	}
}

// TestTypeBoundMethodReceiverExit: an exported method's receiver type is an
// exit, so a type only the receiver's fields reach is in the bound.
func TestTypeBoundMethodReceiverExit(t *testing.T) {
	b := typeBoundSrc(t, `package p

type T struct{ rows [][]string }

func (t *T) Add() {}
`)
	if _, ok := b.reached["[][]string"]; !ok {
		t.Errorf("the receiver's field type is not reached: %v", sortedKeys(b.reached))
	}
}

// TestTypeBoundLibraryResultExit: the declared result of a /p/ library call
// is an exit.
func TestTypeBoundLibraryResultExit(t *testing.T) {
	b := typeBoundSrc(t, `package p

import "strings"

func F(s string) {
	parts := strings.Split(s, ",")
	_ = parts
}
`)
	if _, ok := b.reached["[]string"]; !ok {
		t.Errorf("a library call's result type is not reached: %v", sortedKeys(b.reached))
	}
}

// TestTypeBoundTupleResult: a multi-value call's tuple type and each of its
// elements are reached.
func TestTypeBoundTupleResult(t *testing.T) {
	b := typeBoundSrc(t, `package p

import "net/url"

func F(raw string) {
	v, _ := url.ParseQuery(raw)
	_ = v
}
`)
	for _, want := range []string{"(net/url.Values, error)", "net/url.Values"} {
		if _, ok := b.reached[want]; !ok {
			t.Errorf("tuple result %q is not reached: %v", want, sortedKeys(b.reached))
		}
	}
}

// TestTypeBoundRealmResultExit: another realm's declared result is an exit,
// so a /p/ value type it returns is in the bound.
func TestTypeBoundRealmResultExit(t *testing.T) {
	b := typeBoundSrc(t, `// PKGPATH: gno.land/r/gnoprove/zbound
package zbound

import "gno.land/r/tests/vm/launderrvictim"

func F() {
	s := launderrvictim.GetBareSlice()
	_ = s
}
`)
	if _, ok := b.reached["[]gno.land/p/demo/tests/launderpkg/v0.Bare"]; !ok {
		t.Errorf("a realm call's result type is not reached: %v", sortedKeys(b.reached))
	}
}

// TestTypeBoundOwnIfaceResult: an own-interface method call's result is an
// exit, so the type it yields is in the bound (A241).
func TestTypeBoundOwnIfaceResult(t *testing.T) {
	tr := typeBoundTranslate(t, `package p

type Row struct{ cells []int }

type src interface{ Get() []*Row }

var s src

func Fill() {
	rows := s.Get()
	rows[0] = &Row{cells: []int{1}}
}
`)
	assertBoundCovers(t, tr)
}

// TestTypeBoundFuncValueResult: a function-value call's result is an exit
// (A241).
func TestTypeBoundFuncValueResult(t *testing.T) {
	tr := typeBoundTranslate(t, `package p

type Row struct{ cells []int }

var gRows []*Row

var cb = func() []*Row { return gRows }

func Fill() {
	rows := cb()
	rows[0] = &Row{cells: []int{1}}
}
`)
	assertBoundCovers(t, tr)
}

// TestTypeBoundLibraryErrorNotEvery: a library call returning (T, error)
// reaches T, never error, so it does not set every (A242).
func TestTypeBoundLibraryErrorNotEvery(t *testing.T) {
	b := typeBoundSrc(t, `package p

import "net/url"

func F(raw string) {
	v, _ := url.ParseQuery(raw)
	_ = v
}
`)
	if b.every != "" {
		t.Errorf("a library call's error result sets every: %q", b.every)
	}
}

// TestTypeBoundLibraryIfaceResultCovered: a library result of interface type
// is an object the flow allocates, so the bound reaches that type itself
// without reaching every (A243).
func TestTypeBoundLibraryIfaceResultCovered(t *testing.T) {
	tr := typeBoundTranslate(t, `package p

import "errors"

type E struct{ s string }

func (e *E) Error() string { return e.s }

func Get() *E {
	err := errors.New("x")
	if e, ok := err.(*E); ok {
		return e
	}
	return nil
}
`)
	assertBoundCovers(t, tr)
}

// TestTypeBoundShallowThenFullIface: a library interface result recorded
// shallowly must not stop a later full reach of the same interface (A244).
func TestTypeBoundShallowThenFullIface(t *testing.T) {
	b := typeBoundSrc(t, `package p

import "errors"

func get() error {
	return errors.New("x")
}

func Leak() error {
	return nil
}
`)
	if b.every == "" {
		t.Error("a full interface reach after a shallow one does not set every")
	}
}
