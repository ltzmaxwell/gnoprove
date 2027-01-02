package main

import (
	"strings"
	"testing"
)

// However a library function gives out an object of its own package state, a
// write to its result is refused. A number or a text it compares with that
// state takes nothing along.
func TestStateALibraryGivesOut(t *testing.T) {
	const lib = `package num

type Box struct {
	V  int
	To *Box
	L  []string
}

var (
	kept  = &Box{V: 1}
	all   = []*Box{kept}
	names = []string{"a", "b"}
)

func (b *Box) Set() { b.V = 2 }

func (b *Box) Put(o *Box) { b.To = o }

func put(b, o *Box) { b.To = o }

func known(s string, l []string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

func two() (int, *Box) { return 1, kept }

func Do(s string) *Box {
	`
	for body, out := range map[string]bool{
		"return &Box{}": false,
		"if !known(s, names) { panic(s) }; return &Box{L: []string{s}}":                         false,
		"b := &Box{}; if known(s, names) { b.L = append(b.L, \"x\"+s) }; return b":              false,
		"b := &Box{}; for _, n := range names { if n == s { b.L = append(b.L, n) } }; return b": false,
		"b := &Box{}; n, _ := two(); b.V = n; return b":                                         false,

		"return kept":                                                true,
		"b := all[0]; return b":                                      true,
		"return (&Box{To: kept}).To":                                 true,
		"var _, b = two(); return b":                                 true,
		"for _, b := range all { return b }; return nil":             true,
		"b := &Box{}; b.Put(kept); return b.To":                      true,
		"b := &Box{}; put(b, kept); return b.To":                     true,
		"var b *Box; f := func(o *Box) { b = o }; f(kept); return b": true,
		"var b *Box; func(o *Box) { b = o }(kept); return b":         true,
	} {
		_, tr := runTempRealms(t, map[string]string{
			"p/gno.land/p/demo/num/gnomod.toml": "module = \"gno.land/p/demo/num\"\ngno = \"0.9\"\n",
			"p/gno.land/p/demo/num/num.gno":     lib + body + "\n}\n",
			"w.gno":                             "// PKGPATH: gno.land/r/demo/w\npackage w\n\nimport \"gno.land/p/demo/num\"\n\nfunc F(cur realm) { num.Do(\"a\").Set() }\n",
		}, "w.gno")
		errs := strings.Join(tr.errs, "\n")
		if said := strings.Contains(errs, "frozen state"); said != out {
			t.Errorf("%s: the library's own object is given out: %v, but the run says %q", body, out, errs)
		}
	}
}
