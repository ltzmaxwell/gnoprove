package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// Every way to give a list a second name, with every way to make the list grow,
// at every place a list can stand: append may leave the objects in two arrays,
// and both are still named, so each of these is outside.
func TestGrownListHasOneName(t *testing.T) {
	const decls = `type N struct{ n int }
type L []*N
type B struct{ l []*N; k int }
type R struct{ rows [][]*N }
var gl []*N
var gk []*N
var gb = &B{}
func id(l []*N) []*N { return l }
func count(l []*N) int { return len(l) }
`
	places := map[string][2]string{ // what makes it, how it is written
		"local":           {"l := []*N{{}}", "l"},
		"package list":    {"gl = []*N{{}}", "gl"},
		"field":           {"b := &B{l: []*N{{}}}", "b.l"},
		"a kept field":    {"gb.l = []*N{{}}", "gb.l"},
		"map":             {`m := map[string][]*N{"a": {{}}}`, `m["a"]`},
		"list of lists":   {"w := [][]*N{{{}}}", "w[0]"},
		"field of a list": {"s := []B{{l: []*N{{}}}}", "s[0].l"},
		"behind a name":   {"l := []*N{{}}; p := &l", "(*p)"},
		"two fields deep": {"r := &R{rows: [][]*N{{{}}}}", "r.rows[0]"},
	}
	names := map[string]string{ // X is the place
		"plain":             "x := X",
		"declared":          "var x = X",
		"declared, typed":   "var x []*N = X",
		"set":               "var x []*N; x = X",
		"beside another":    "i, x := 1, X; _ = i",
		"part":              "x := X[:1]",
		"all of it":         "x := X[:]",
		"brackets":          "x := (X)",
		"converted":         "x := L(X)",
		"through a call":    "x := id(X)",
		"call, converted":   "x := id([]*N(L(X)))",
		"through a result":  "x := back(X)",
		"a literal's field": "y := B{l: X}; x := y.l",
		"behind a literal":  "y := &B{l: X}; x := y.l",
		"in a list":         "y := [][]*N{X}; x := y[0]",
		"added to a list":   "var y [][]*N; y = append(y, X); x := y[0]",
		"in a map":          "y := map[int][]*N{1: X}; x := y[1]",
		"put in a map":      "y := map[int][]*N{}; y[1] = X; x := y[1]",
		"kept":              "gk = X; x := gk",
		"walked":            "var x []*N; for _, v := range [][]*N{X} { x = v }",
		"grown itself":      "x := append(X, &N{})",
		"grown in a call":   "x := append(id(X), &N{})",
		"through a pointer": "q := &X; x := *q",
	}
	grow := map[string]string{
		"again":       "X = append(X, &N{})",
		"two":         "X = append(X, &N{}, &N{})",
		"twice":       "X = append(append(X, &N{}), &N{})",
		"brackets":    "X = (append((X), &N{}))",
		"in a loop":   "for i := 0; i < 2; i++ { X = append(X, &N{}) }",
		"in a branch": "if len(X) > 0 { X = append(X, &N{}) }",
		"converted":   "X = []*N(append(L(X), &N{}))",
		"by pointer":  "h := &X; add(h)",
		"by another":  "X = more(X)",
	}
	helpers := map[string]string{
		"add(":  "func add(l *[]*N) { *l = append(*l, &N{}) }\n",
		"more(": "func more(l []*N) []*N { return append(l, &N{}) }\n",
		"back(": "func back(l []*N) (r []*N) { r = l; return }\n",
	}
	n := 0
	for pn, p := range places {
		// without the growth and the second name there is nothing to find
		if out := outsideOf(t, rangeSource(decls+"func F() int { "+p[0]+"; return count("+p[1]+") }\n")); len(out) > 0 {
			t.Errorf("%s alone: %q", pn, out)
		}
		for nn, name := range names {
			for gn, g := range grow {
				if pn == "map" && strings.Contains(name+g, "&X") {
					continue // has no address
				}
				body := fmt.Sprintf("%s; %s; %s; return len(x) + count(%s)", p[0], strings.ReplaceAll(name, "X", p[1]), strings.ReplaceAll(g, "X", p[1]), p[1])
				with := decls
				for call, h := range helpers {
					if strings.Contains(name+g, call) {
						with += h
					}
				}
				src := rangeSource(with + "func F() int { " + strings.ReplaceAll(body, "; ", "\n") + " }\n")
				if out := rangeNames(outsideOf(t, src)); !slices.Contains(out, outHolders) || slices.Contains(out, outUntyped) {
					t.Errorf("%s / %s / %s: got %q\n%s", pn, nn, gn, out, body)
				}
				n++
			}
		}
	}
	t.Logf("%d programs", n)
}

// A list inside a struct or array that is given by value is still the caller's.
func TestGrownListOfTheCaller(t *testing.T) {
	const decls = "type N struct{ n int }\ntype S struct{ l []*N }\n"
	for name, body := range map[string]string{
		"itself":      "func F(l []*N) { l = append(l, &N{}) }",
		"in a struct": "func F(s S) { s.l = append(s.l, &N{}) }",
		"receiver":    "func (s S) F() { s.l = append(s.l, &N{}) }",
		"brackets":    "func F(s S) { (s).l = append((s).l, &N{}) }",
		"in an array": "func F(a [2][]*N) { a[0] = append(a[0], &N{}) }",
	} {
		if out := rangeNames(outsideOf(t, rangeSource(decls+body+"\n"))); !slices.Contains(out, outHolders) {
			t.Errorf("%s: %q", name, out)
		}
	}
}

// A list of a loop's head lives through all its rounds, one of its body does not.
func TestGrownListOfALoop(t *testing.T) {
	const decls = "type N struct{ n int }\n"
	for src, inside := range map[string]bool{
		"func F() (k []*N) { for l, i := []*N{{}}, 0; i < 2; i++ { if i == 0 { k = append(l, &N{}) } }; return }": false,
		"func F() (k []*N) { for l := []*N{{}}; len(k) < 2; { k = append(l, &N{}) }; return }":                    false,
		"func F() (k []*N) { for i := 0; i < 2; i++ { l := []*N{{}}; k = append(l, &N{}) }; return }":             true,
	} {
		if out := rangeNames(outsideOf(t, rangeSource(decls+src+"\n"))); slices.Contains(out, outHolders) == inside {
			t.Errorf("%s: %q", src, out)
		}
	}
}

// What one name may do with a list that grows.
func TestGrownListInside(t *testing.T) {
	const decls = "type N struct{ n int }\ntype B struct{ l []*N; m map[string][]*N; rows [][]*N }\nvar gl []*N\nvar gb = &B{}\n" +
		"func count(l []*N) int { return len(l) }\nfunc first(l []*N) int { l[0].n++; return l[0].n + count(l) }\n"
	for name, body := range map[string]string{
		"package list":     "func F() int { gl = append(gl, &N{}); return gl[0].n + len(gl) + count(gl) }",
		"field":            "func F(b *B) int { b.l = append(b.l, &N{n: 1}, nil); return first(b.l) }",
		"by pointer":       "func add(l *[]*N) { *l = append(*l, &N{}) }\nfunc F() { add(&gl); add(&gb.l) }",
		"method":           "func (b *B) add(n int) { b.l = append(b.l, &N{n: n}) }\nfunc F() int { gb.add(2); gb.add(3); return count(gb.l) }",
		"map":              "func F(k string) { gb.m[k] = append(gb.m[k], &N{}) }",
		"rows":             "func F(i int) { gb.rows[i] = append(gb.rows[i], &N{}); gb.rows = append(gb.rows, nil) }",
		"walked":           "func F() int { k := 0; for _, x := range gl { k += x.n }; gl = append(gl, &N{}); return k }",
		"cut, then grown":  "func F() { gl = gl[:1]; gl = append(gl, &N{}) }",
		"made and given":   "func F(k int) []*N { l := make([]*N, 0, 2); for i := 0; i < k; i++ { l = append(l, &N{n: i}) }; return l }",
		"made and kept":    "func F() { var l []*N; l = append(l, &N{}); gb.l = l }",
		"given early":      "func F(k int) []*N { var l []*N; if k == 0 { return l }; l = append(l, &N{}); return l }",
		"a named result":   "func F() (l []*N) { l = append(l, &N{}); return l }",
		"a plain return":   "func F() (l []*N) { l = append(l, &N{}); return }",
		"against nil":      "func F() bool { gl = append(gl, &N{}); return gl == nil }",
		"another type":     "type M struct{ n int }\nvar gm = []*M{{}}\nfunc F() int { a := gm; gl = append(gl, &N{}); return len(a) }",
		"grown by nothing": "func F() int { a := []*N{{}}; b := a; return len(append([]*N{{}}, &N{})) + len(a) + len(b) }",
	} {
		t.Run(name, func(t *testing.T) {
			if out := outsideOf(t, rangeSource(decls+body)); len(out) > 0 {
				t.Errorf("outside: %q", out)
			}
		})
	}
}
