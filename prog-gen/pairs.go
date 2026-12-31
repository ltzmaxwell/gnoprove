package main

import (
	"fmt"
	"math/rand"
	"regexp"
	"strings"
)

// The pairs: every type, taken from every kind of place, used in every way.
// Most combinations are not Go; the type checker drops those.

// pairType is a type under test. V stands for a variable of the type.
type pairType struct{ typ, a, b, change, show string }

const flagShow = "if V { r = r*13 + 1 } else { r = r * 13 }"

var pairTypes = []pairType{
	{"int", "3", "5", "V = 6", "r = r*13 + V"},
	{"N", "N(3)", "N(5)", "V = 6", "r = r*13 + int(V)"},
	{"uint8", "uint8(3)", "uint8(250)", "V += 9", "r = r*13 + int(V)"},
	{"bool", "true", "false", "V = !V", flagShow},
	{"F", "F(true)", "F(false)", "V = !V", flagShow},
	{"string", `"abc"`, `"de"`, `V += "x"`, "r = r*13 + len(V)"},
	{"W", `W("abc")`, `W("de")`, `V += "x"`, "r = r*13 + len(V)"},
	{"S", "S{1, 2}", "S{3, 4}", "V.X = 7", "r = r*13 + V.X*3 + V.Y"},
	{"O", "O{S{1, 2}, 3}", "O{S{4, 5}, 6}", "V.X = 7", "r = r*13 + V.X*3 + V.Z"},
	{"D", "D{S{1, 2}, 3}", "D{S{4, 5}, 6}", "V.in.X = 7", "r = r*13 + V.in.X*3 + V.Z"},
	{"G", "G{D{S{1, 2}, 3}, 4}", "G{D{S{4, 5}, 6}, 7}", "V.d.in.X = 7", "r = r*13 + V.d.in.X*3 + V.d.Z + V.Z"},
	{"*S", "&S{1, 2}", "&S{3, 4}", "V.X = 7", "if V != nil { r = r*13 + V.X*3 + V.Y }"},
	{"*S", "(*S)(nil)", "&S{3, 4}", "V.X = 7", "r = r*13 + V.X*3 + V.Y"},
	{"[2]int", "[2]int{1, 2}", "[2]int{3, 4}", "V[0] = 7", "r = r*13 + V[0]*3 + V[1]"},
	{"A", "A{1, 2}", "A{3, 4}", "V[0] = 7", "r = r*13 + V[0]*3 + V[1]"},
	{"[2]S", "[2]S{{1, 2}, {3, 4}}", "[2]S{{5, 6}, {7, 8}}", "V[0].X = 7", "r = r*13 + V[0].X*3 + V[1].Y"},
	{"[]int", "[]int{1, 2}", "[]int{3, 4}", "if len(V) > 0 { V[0] = 7 }", "if len(V) > 1 { r = r*13 + V[0]*3 + V[1] }"},
	{"L", "L{1, 2}", "L{3, 4}", "if len(V) > 0 { V[0] = 7 }", "if len(V) > 1 { r = r*13 + V[0]*3 + V[1] }"},
	{"map[int]int", "map[int]int{0: 1, 1: 2}", "map[int]int{0: 3}", "if V != nil { V[0] = 7 }", "r = r*13 + V[0]*3 + V[1]"},
	{"any", "any(3)", "any(N(5))", "V = 6", "if n, ok := V.(int); ok { r = r*13 + n } else { r = r*13 + 12 }"},
	{"I", "I(S{1, 2})", "I(N(5))", "V = N(6)", "if n, ok := V.(N); ok { r = r*13 + int(n) } else { r = r*13 + 12 }"},
}

// pairSource is where the value comes from: lines before, the place E, and
// a line that changes it afterwards ("" when nothing can).
type pairSource struct{ name, before, e, after string }

var pairSources = []pairSource{
	{"local", "a := LA", "a", "a = LB"},
	{"local in place", "a := LA", "a", "CH(a)"},
	{"state", "st.g = LA", "st.g", "st.g = LB"},
	{"behind a pointer", "a := LA; p := &a", "*p", "a = LB"},
	{"written by a pointer", "a := LA; p := &a", "a", "*p = LB"},
	{"captured", "a := LA; set := func() { a = LB }", "a", "set()"},
	{"field", "b := B{V: LA}", "b.V", "b.V = LB"},
	{"field in place", "b := B{V: LA}", "b.V", "CH(b.V)"},
	{"field by pointer", "b := &B{V: LA}; c := b", "b.V", "c.V = LB"},
	{"whole struct", "b := &B{V: LA}", "b.V", "*b = B{V: LB}"},
	{"promoted field", "b := E{B: B{V: LA}}", "b.V", "b.B = B{V: LB}"},
	{"promoted by pointer", "in := &B{V: LA}; b := EP{in}", "b.V", "in.V = LB"},
	{"slice element", "xs := []T{LA, LB}", "xs[0]", "xs[0] = LB"},
	{"shared element", "xs := []T{LA, LB}; ys := xs[:1]", "ys[0]", "xs[0] = LB"},
	{"element by a call", "xs := []T{LA, LB}", "xs[ix(st)]", "xs[1] = LA"},
	{"array element", "xs := [2]T{LA, LB}", "xs[1]", "xs[1] = LA"},
	{"map element", "m := map[int]T{1: LA}", "m[1]", "m[1] = LB"},
	{"map element by a call", "m := map[int]T{1: LA}", "m[ix(st)]", "m[1] = LB"},
	{"no such key", "m := map[int]T{1: LA}", "m[2]", "m[2] = LB"},
	{"a map's struct", "m := map[int]B{1: {V: LA}}", "m[1].V", "m[1] = B{V: LB}"},
	{"a map's pointer", "m := map[int]*B{1: {V: LA}}", "m[1].V", "m[1].V = LB"},
	{"a call", "st.g = LA", "mk(st)", "st.g = LB"},
	{"a method", "b := &B{V: LA}", "b.Get(st)", "b.V = LB"},
	{"a field of a call", "st.h.V = LA", "at(st).V", "st.h.V = LB"},
	{"a literal", "", "LA", ""},
	{"a conversion", "a := LA", "(T)(a)", "a = LB"},
	{"a type assertion", "var i any = LA", "i.(T)", "i = LB"},
	{"behind nil", "var p *T", "*p", ""},
	{"a field of nil", "var b *B", "b.V", ""},
	{"promoted by nil", "var b EP", "b.V", ""},
	{"past the end", "xs := []T{LA}", "xs[1]", ""},
	{"past the end by a call", "xs := []T{LA}", "xs[ix(st)]", ""},
	{"a map's nil", "m := map[int]*B{}", "m[1].V", ""},
	{"another type", "var i any = 2.5", "i.(T)", ""},
	{"a call of nil", "var fl func() T", "fl()", ""},
	{"a division", "a := LA", "(a / T(st.cnt))", ""},
	{"a function literal", "a := LA; fl := func() T { st.cnt++; return a }", "fl()", "a = LB"},
}

// pairUses are the ways to use E. CH(x) changes x, SH(x) adds it to r.
var pairUses = []string{
	"v := E; AFTER; SH(v)",
	"v := E; CH(v); SH(v)",
	"var i any = E; AFTER; if v, ok := i.(T); ok { SH(v) } else { r = 5 }",
	"var i any = E; switch i.(type) { case int: r = 1; case N: r = 2; case bool: r = 3; case F: r = 4; case string: r = 5; case W: r = 6; case [2]int: r = 7; case A: r = 8; case []int: r = 9; case L: r = 10; case S: r = 11 }",
	"if any(E) == any(LA) { r = 1 }",
	"if E == LA { r = 1 }; if E != LB { r += 2 }",
	"r = E.M()",
	"f := E.M; AFTER; r = f()",
	"f := E.M; r = f() + f()",
	"E.PM(); r = 1",
	"f := E.PM; AFTER; f()",
	"p := &E; AFTER; SH((*p))",
	"p := &E; *p = LB; SH((*p))",
	"p := &E; CH((*p)); r += 1",
	"f := func(v T) { CH(v); SH(v) }; f(E)",
	"f := func() { defer func(v T) { SH(v) }(E); AFTER }; f()",
	"f := func() (o T) { defer func() { CH(o) }(); return E }; v := f(); SH(v)",
	"f := func() (o T) { q := &o; o = E; CH((*q)); return o }; v := f(); SH(v)",
	"f := func() (o T) { q := &o; defer func() { SH((*q)) }(); return E }; v := f(); SH(v)",
	"w := B{V: E}; AFTER; SH(w.V)",
	"w := &B{V: E}; CH(w.V); SH(w.V)",
	"w := []T{E, E}; AFTER; CH(w[1]); SH(w[0])",
	"w := [2]T{1: E}; AFTER; SH(w[1])",
	"w := map[int]T{1: E}; AFTER; SH(w[1])",
	"w := append([]T{}, E); AFTER; SH(w[0])",
	"v, w := E, LB; v, w = w, v; SH(v); SH(w)",
	"v := LB; E, v = v, E; SH(v)",
	"var v, w = E, E; CH(v); SH(w)",
	"k := 0; w := []T{LA, LB}; k, w[k] = 1, E; SH(w[0]); r += k",
	"E = LB",
	"E++",
	"E += LB",
	"E -= 4",
	"E *= 77",
	"E <<= 3",
	"r = int(E << 5)",
	"if E<<62 > 0 { r = 1 }",
	"r = int(E / 2 % 2)",
	"E.X++",
	"E.X += st.cnt + 2",
	"E.S = S{8, 9}",
	"p := &E.in; AFTER; p.X = 8; SH(E)",
	"p := &E.in; p.X = 8; v := E; p.X = 9; SH(v)",
	"p := &E.in; E = LB; SH(E); r += p.X",
	"p := &E.d; p.in.X = 8; v := E; CH(v); SH(E); r += p.Z",
	"p := &E.d.in; p.X = 8; v := E.d; v.in.Y = 9; SH(E); r += v.in.X",
	"p := &E.d.in; q := &E.d; *q = D{S{7, 8}, 9}; SH(E); r += p.X",
	"E.in = S{8, 9}; AFTER; SH(E)",
	"f := E.in.M; AFTER; r = f()",
	"f := E.in.PM; AFTER; f(); SH(E)",
	"f := E.d.in.M; AFTER; r = f()",
	"E[0]++",
	"E[0] += 2",
	"E[1], E[0] = E[0], E[1]",
	"E[ix(st)]++",
	"v := E[:1]; AFTER; r = len(v)",
	"v := E[1:]; if any(v) == any(\"bc\") { r = 1 }",
	"v := E[:1]; v[0] = 8; r = v[0]",
	"v := append(E, 9); AFTER; r = v[len(v)-1] + len(v)",
	"v := append(E[:1], 9); r = v[1]",
	"E = append(E, 9)",
	"r = len(E)",
	"for j, q := range E { r = r*13 + int(q) + j; if j == 0 { AFTER } }",
	"for j := range E { r += j + 1; CH(E) }",
	"v, ok := E; if ok { SH(v) }",
	"var v T; var ok F; v, ok = E; SH(v); if any(ok) == any(true) { r = 50 }",
	"var v any; v, _ = E, 1; if _, ok := v.(T); ok { r = 1 }",
	"switch E { case LB: r = 1; case LA: r = 2; default: r = 3 }",
	"switch v := any(E).(type) { case T: AFTER; SH(v) }",
	"f := func() T { return E }; AFTER; v := f(); SH(v)",
	"f := func() { CH(E) }; f(); r = 1",
	"v := E; f := func() { v = LB }; f(); SH(v)",
	"if v := E; st.cnt < 9 { CH(v); SH(v) }",
	"for z := 0; z < 2; z++ { v := E; CH(v); SH(v); AFTER }",
	"r = int(E) + st.cnt",
	"r = int(uint8(E) + 250)",
	"r = int(int8(E) * 60)",
	"if string(E) == \"abc\" { r = 1 }",
	"if E + \"x\" == \"abcx\" { r = 1 }",
	"v := S(E); r = v.X",
	"v := []int(E); AFTER; r = v[0]",
	"v := N(E); if any(v) == any(3) { r = 1 }",
	"v := I(E); AFTER; r = v.M()",
	"m2 := map[T]int{E: 4}; AFTER; r = m2[LA]",
	"m2 := map[any]int{E: 4}; r = m2[LA] + m2[3]",
	"delete(E, 0); r = len(E)",
	"if E == nil { r = 1 }",
	"copy(E, []int{8}); r = E[0]",
}

func pairCount() int { return len(pairTypes) * len(pairSources) * len(pairUses) }

// pairIDs is share number seed of n combinations, from all of them shuffled:
// the first n as they are numbered would hold few of the uses.
func pairIDs(seed int64, n int) []int {
	all := rand.New(rand.NewSource(1)).Perm(pairCount())
	at := int(seed*int64(n)) % len(all)
	return append(all[at:], all[:at]...)[:n]
}

// pairName says in words which combination id is.
func pairName(id int) (t pairType, s pairSource, use string) {
	t = pairTypes[id%len(pairTypes)]
	id /= len(pairTypes)
	return t, pairSources[id%len(pairSources)], pairUses[id/len(pairSources)]
}

// fill replaces CH(x) and SH(x) by the type's own lines.
func (t pairType) fill(s string) string {
	for _, m := range []struct{ name, line string }{{"CH(", t.change}, {"SH(", t.show}} {
		for {
			before, rest, ok := strings.Cut(s, m.name)
			if !ok {
				break
			}
			end, open := 0, 1
			for ; open > 0; end++ {
				switch rest[end] {
				case '(':
					open++
				case ')':
					open--
				}
			}
			s = before + strings.ReplaceAll(m.line, "V", rest[:end-1]) + rest[end:]
		}
	}
	return s
}

func pairProgram(_ int64, id int) string {
	t, src, use := pairName(id)
	place := ""
	if strings.Contains(src.after, "= LB") || strings.Contains(src.after, "CH(") {
		place = "v9 := " + src.e + "; SH(v9)"
	}
	if src.after == "" {
		use = strings.NewReplacer("AFTER; ", "", " AFTER }", " }").Replace(use)
	}
	body := replaceWord(use, "AFTER", src.after)
	body = replaceWord(body, "E", src.e)
	body = strings.Trim(src.before+"\n"+body+"\n"+place, "\n")
	body = t.fill(body)
	for _, r := range [][2]string{{"LA", t.a}, {"LB", t.b}, {"T", t.typ}} {
		body = replaceWord(body, r[0], r[1])
	}
	decls := `type N int
// @ ensures result == int(n)
func (n N) M() int { return int(n) }
// @ requires n != nil
func (n *N) PM() { *n = 9 }
type F bool
type W string
type L []int
type A [2]int
type S struct{ X, Y int }
// @ ensures result == s.X*3 + s.Y
func (s S) M() int { return s.X*3 + s.Y }
// @ requires s != nil
func (s *S) PM() { s.X = 9 }
type O struct { S; Z int }
type D struct { in S; Z int }
type G struct { d D; Z int }
type I interface{ M() int }
type B struct { V T; n int }
// @ requires b != nil && st != nil
// @ ensures st.cnt == old(st.cnt) + 1
func (b *B) Get(st *St) T { st.cnt++; return b.V }
type E struct { B }
type EP struct { *B }
type St struct { cnt int; g T; h *B }
// @ requires st != nil
// @ ensures result == 1 && st.cnt == old(st.cnt) + 1
func ix(st *St) int { st.cnt++; return 1 }
// @ requires st != nil
MKRULE
func mk(st *St) T { st.cnt++; return st.g }
// @ requires st != nil
// @ ensures st.cnt == old(st.cnt) + 1 && result == st.h
func at(st *St) *B { st.cnt++; return st.h }
`
	rule := "// @ ensures st.cnt == old(st.cnt) + 1"
	if !strings.ContainsAny(t.typ[:1], "*ILm") && t.typ != "any" && !strings.HasPrefix(t.typ, "[]") {
		rule += " && result == st.g"
	}
	decls = replaceWord(strings.Replace(decls, "MKRULE", rule, 1), "T", t.typ)
	all := decls + "\nfunc P() int {\nr := 0\nst := &St{h: &B{}}\n" + body + "\nreturn r*13 + st.cnt\n}\n"
	// Each program's names are its own: many share a file on the VM.
	for _, n := range []string{"N", "F", "W", "L", "A", "S", "O", "D", "G", "I", "B", "E", "EP", "St", "ix", "mk", "at", "P"} {
		all = replaceWord(all, n, fmt.Sprintf("%s%d", n, id))
	}
	return all
}

func replaceWord(s, old, new string) string {
	return regexp.MustCompile(`\b`+old+`\b`).ReplaceAllLiteralString(s, new)
}
