package main

import (
	"strings"
	"testing"
)

// TestLibraryWritesForeign: a write of another realm's box by library code is
// seen behind an interface, and after library code moved the box.
func TestLibraryWritesForeign(t *testing.T) {
	const lib = `package vref

type Box struct{ V int }
type Ref struct {
	B *Box
	N int
}
type Out struct{ R *Ref }
type Doer interface{ Do() }
type Taker interface{ Take(b *Box) }
type Ptr struct{ N int }

func (p *Ptr) Take(b *Box) { b.V = 9 }


func (r Ref) Do()              { r.B.V = 9 }
func (r Ref) Take(b *Box)      { b.V = 9 }
func (r *Ref) Run()            { r.B.V = 9 }
func (r *Ref) Copy(o *Ref)     { r.B = o.B }
func (r *Ref) Inner() *Box     { return r.B }
func (b *Box) Get() int        { return b.V }
func Copy(a, b *Ref)           { a.B = b.B }
func CopyIn(a, b *Out)         { a.R.B = b.R.B }

func Fill(s []*Box, b *Box) { s[0] = b }
func Put(a *Ref, b *Box)       { a.B = b }
func Key(m map[*Box]int, b *Box) { m[b] = 1 }
func Sum(a, b *Ref)            { a.N = b.B.V }
func Write(b *Box)             { b.V = 9 }
func Read(b *Box) int          { return b.V }
func First(r *Ref) *Box        { return r.B }
`
	const boxes = "// PKGPATH: gno.land/r/demo/boxes\npackage boxes\n\nimport \"gno.land/p/demo/vref\"\n\nvar box = &vref.Box{V: 1}\nvar ptr = &vref.Ptr{}\nvar ref = vref.Ref{B: box}\n\nfunc Get() vref.Doer { return ref }\nfunc Ptr() vref.Taker { return ptr }\nfunc Taker() vref.Taker { return ref }\nfunc Box() *vref.Box { return box }\n"
	const head = "// PKGPATH: gno.land/r/demo/w\npackage w\n\nimport (\n\t\"gno.land/p/demo/vref\"\n\t\"gno.land/r/demo/boxes\"\n)\n\nvar _ = vref.Read\nvar _ = boxes.Box\n\n"
	for name, c := range map[string]struct {
		body string
		bad  bool
	}{
		"behind an interface": {"func Set(cur realm) { r := boxes.Get(); r.Do() }\n", true},
		"in its argument":     {"func Set(cur realm) { var r vref.Taker = vref.Ref{}; r.Take(boxes.Box()) }\n", true},
		"by another's method": {"func Set(cur realm) { r := boxes.Ptr(); r.Take(&vref.Box{}) }\n", true},
		"copied":              {"func Set(cur realm) { a, b := &vref.Ref{}, &vref.Ref{B: boxes.Box()}; vref.Copy(a, b); a.Run() }\n", true},
		"copied by a method":  {"func Set(cur realm) { a, b := &vref.Ref{}, &vref.Ref{B: boxes.Box()}; a.Copy(b); a.Run() }\n", true},
		"copied inside":       {"func Set(cur realm) { a, b := &vref.Out{R: &vref.Ref{}}, &vref.Out{R: &vref.Ref{B: boxes.Box()}}; vref.CopyIn(a, b); a.R.Run() }\n", true},
		"copied, then read":   {"func Set(cur realm) { a, b := &vref.Ref{}, &vref.Ref{B: boxes.Box()}; vref.Copy(a, b); x := a.B; vref.Write(x) }\n", true},
		"put, then read":      {"func Set(cur realm) { a := &vref.Ref{}; vref.Put(a, boxes.Box()); x := a.B; vref.Write(x) }\n", true},
		"put, then written":   {"func Set(cur realm) { a := &vref.Ref{}; vref.Put(a, boxes.Box()); a.B.V = 9 }\n", true},
		"as a map's key":      {"func Set(cur realm) { m := map[*vref.Box]int{}; vref.Key(m, boxes.Box()); for k := range m { vref.Write(k) } }\n", true},
		"beside, not moved":   {"func Set(cur realm) { a, b := &vref.Ref{B: &vref.Box{}}, &vref.Ref{B: boxes.Box()}; vref.Sum(a, b); a.Run() }\n", false},
		"into a slice":        {"func Set(cur realm) { s := []*vref.Box{nil}; vref.Fill(s, boxes.Box()); vref.Write(s[0]) }\n", true},
		"handed back":         {"func Set(cur realm) { r := &vref.Ref{B: boxes.Box()}; vref.Write(vref.First(r)) }\n", true},
		"by a getter":         {"func Set(cur realm) { r := &vref.Ref{B: boxes.Box()}; vref.Write(r.Inner()) }\n", true},
		"own behind iface":    {"func Set(cur realm) { var r vref.Doer = vref.Ref{B: &vref.Box{}}; r.Do() }\n", false},
		"own copied":          {"func Set(cur realm) { a, b := &vref.Ref{}, &vref.Ref{B: &vref.Box{}}; vref.Copy(a, b); a.Run() }\n", false},
		"only read":           {"func Set(cur realm) { println(vref.Read(boxes.Box())) }\n", false},
	} {
		vpr, tr := runTempRealms(t, map[string]string{"boxes.gno": boxes, "w.gno": head + c.body,
			"p/gno.land/p/demo/vref/vref.gno": lib, "p/gno.land/p/demo/vref/gnomod.toml": "module = \"gno.land/p/demo/vref\"\ngno = \"0.9\"\n"}, "w.gno")
		why := strings.Join(tr.refusals(), "\n")
		got := strings.Contains(why, "the VM rejects that write") || strings.Contains(vpr, "// write check:")
		if got != c.bad {
			t.Errorf("%s: caught %v, want %v: %s\n%s", name, got, c.bad, why, vpr[max(0, strings.LastIndex(vpr, "method Set")):])
		}
	}
}
