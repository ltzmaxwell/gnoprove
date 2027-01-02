package main

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// outsideOf is what puts the files of a fresh folder outside the tested range;
// the first is the one that is translated.
func outsideOf(t *testing.T, files ...string) []string {
	t.Helper()
	dir := t.TempDir()
	for i, body := range files {
		if err := os.WriteFile(filepath.Join(dir, string(rune('a'+i))+".gno"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return rangeOf(t, filepath.Join(dir, "a.gno"))
}

// saysPassed reports a line that calls a run proved, in or outside the range.
func saysPassed(out string) bool { return passedLine.MatchString(out) }

var passedLine = regexp.MustCompile(`(?m)^(verified|conditional) [0-9]`)

func rangeOf(t *testing.T, target string) []string {
	t.Helper()
	paths, err := inputFiles(target)
	if err != nil {
		t.Fatal(err)
	}
	var raws [][]byte
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		raws = append(raws, normalizeSpecCommentPrefix(b))
	}
	_, tis := inPlainGno(paths, raws)
	return (&translator{written: writtenIn(tis)}).outsideSource()
}

func TestRangeInside(t *testing.T) {
	for name, src := range map[string]string{
		"plain values": `
const top = 3
var total int
type Kind uint8
func F(a int, s string, b bool, k Kind, w address) (n int, err error) {
	for i := 0; i < a; i++ {
		if i == top { break }
		n += i
	}
	for _, c := range s { if c == 'x' { continue }; n++ }
	switch { case b: total++; case k > 2: return 0, errors.New("no") }
	return n, nil
}`,
		"structs, lists and maps": `
type Node struct { next *Node; n int }
var tags [3]string
type Box struct { nodes []*Node; by map[string]int; rows [][]int }
var box = &Box{by: map[string]int{}}
// @ requires acc(b.nodes) && i >= 0
// @ ensures b.nodes == old(b.nodes)
// @ ensures forall k int :: 0 <= k && k < 3 ==> len(string(k)) >= 0
func (b *Box) At(i int) int {
	if i < len(b.nodes) { return b.nodes[i].n }
	return len(tags[0])
}
func (b *Box) Add(n int) { b.nodes = append(b.nodes, &Node{n: n}) }
func New() *Box { b := &Box{}; b.by = make(map[string]int); return b }
func Same(b *Box) *Box { return b }
func Put(k string, v int) { box.by[k] = v; delete(box.by, "") }`,
		"text and the standard library": `
// @ use std/strings
// @ ensures strings.HasPrefix(result, "a")
func F(l []string, n int) string {
	var b strings.Builder
	b.WriteString(strings.Join(l, ","))
	b.WriteString(strconv.Itoa(n))
	if n > 9 { panic("big: " + b.String()) }
	println(n, b.Len())
	return "a" + b.String()
}`,
		"who called": `
var owner address
func init(cur realm) { owner = cur.Previous().Address() }
func Set(cur realm, a address) {
	if cur.Previous().Address() != owner { panic("no") }
	set(cur, a)
}
func set(_ realm, a address) { if a.IsValid() { owner = a }; println(a) }`,
		"prose that names the mark": "// Its rules (the // @ lines) stand elsewhere.\nfunc F() {}",
		"a name hidden by a local":  "func F(n int) int { ownable := n; return ownable }",
	} {
		t.Run(name, func(t *testing.T) {
			if out := outsideOf(t, rangeSource(src)); len(out) > 0 {
				t.Errorf("outside: %s", out)
			}
		})
	}
}

// rangeSource is a package of src with the imports it uses.
func rangeSource(src string) string {
	head := "package prog\n"
	for name, path := range map[string]string{
		"strings": "strings", "strconv": "strconv", "errors": "errors", "time": "time", "math": "math",
		"ownable": "gno.land/p/nt/ownable/v0", "ufmt": "gno.land/p/nt/ufmt/v0", "avl": "gno.land/p/nt/avl/v0",
		"users": "gno.land/r/sys/users", "testing": "testing", "runtime": "chain/runtime", "std": "std",
	} {
		for _, l := range strings.Split(src, "\n") {
			if code, _, _ := strings.Cut(l, "//"); strings.Contains(code, name+".") {
				head += "import \"" + path + "\"\n"
				break
			}
		}
	}
	return head + src + "\n"
}

func TestRangeOutside(t *testing.T) {
	for _, c := range []struct{ name, want, src string }{
		{"function parameter", outFuncValue, "func F(f func()) { f() }"},
		{"function literal", outFuncValue, "func F() { func() {}() }"},
		{"function field", outFuncValue, "type T struct { f func() }"},
		{"function name as a value", outFuncValue, "func G() {}\nfunc F() bool { g := G; g(); return true }"},
		{"method value", outFuncValue, "type T struct{ n int }\nfunc (t *T) M() {}\nfunc F(t *T) { m := t.M; m() }"},
		{"any", outIface, "func F(a any) {}"},
		{"empty interface", outIface, "func F(a interface{}) {}"},
		{"own interface", outIface, "type I interface{ M() }"},
		{"interface in a list", outIface, "var l []any"},
		{"type assertion", outIface, "type E struct{ n int }\nfunc (e *E) Error() string { return \"\" }\nfunc F(err error) bool { _, ok := err.(*E); return ok }"},
		{"own error type", outIface, "type E struct{ n int }\nfunc (e *E) Error() string { return \"\" }"},
		{"print of a type with methods", outIface, "type K int\nfunc (k K) String() string { return \"\" }\nfunc F(k K) { println(k) }"},
		{"panic with an object", outIface, "type T struct{ n int }\nfunc F(t *T) { panic(t) }"},
		{"library function", outOtherFunc, "func F(n int) string { return ufmt.Sprintf(\"%d\", n) }"},
		{"another realm", outRealm, "func F(cur realm) { users.ResolveName(\"a\") }"},
		{"library object", outObject, "var t avl.Tree"},
		{"library pointer", outObject, "func F(o *ownable.Ownable) {}"},
		{"time", outObject, "func F() int64 { return time.Now().Unix() }"},
		{"library variable", outOtherVar, "func F() error { return ownable.ErrUnauthorized }"},
		{"struct in a struct", outNested, "type A struct{ n int }\ntype B struct{ a A }"},
		{"embedded struct", outNested, "type A struct{ n int }\ntype B struct{ *A }"},
		{"array in a struct", outNested, "type A struct{ n [2]int }"},
		{"array of structs", outNested, "type A struct{ n int }\nvar l [2]A"},
		{"map of structs", outNested, "type A struct{ n int }\nvar m map[string]A"},
		{"float", outFloat, "func F(x float64) bool { return x > 0 }"},
		{"float constant", outFloat, "func F() int { return int(1.5 * 2) }"},
		{"float by another name", outFloat, "type real = float32\nvar r real"},
		{"map range", outMapRange, "func F(m map[string]int) (n int) { for range m { n++ }; return }"},
		{"defer", outJump, "func G() {}\nfunc F() { defer G() }"},
		{"goto", outJump, "func F() { goto end\nend:\n}"},
		{"label", outJump, "func F() {\nout:\n\tfor { break out }\n}"},
		{"fallthrough", outJump, "func F(n int) { switch n { case 1: fallthrough; default: } }"},
		{"kept realm", outRealmKept, "func F(cur realm) { c := cur; _ = c }"},
		{"list of realms", outRealmKept, "func f(rs ...realm) int { return len(rs) }\nfunc F(cur realm) int { return f(nil, cur) }"},
		{"kept library realm", outRealmKept, "var last runtime.Realm\nfunc F() string { return last.PkgPath() }"},
		{"library realm in a struct", outRealmKept, "type T struct{ by runtime.Realm }\nfunc F(t *T) string { return t.by.PkgPath() }"},
		{"pointer to a pointer", outUnknown, "func F(p **int) {}"},
		{"struct as a key", outUnknown, "type K struct{ n int }\nvar m map[K]int"},
		{"dot import", outUnknown, "import . \"strings\"\nfunc F() string { return ToUpper(\"a\") }"},
		{"type error", outUntyped, "func F() int { return \"a\" }"},
		{"unknown name", outUntyped, "func F() int { return missing() }"},
		{"unknown import", outUntyped, "import \"gno.land/p/nobody/none\"\nfunc F() { none.X() }"},

		{"nopanic", outNopanic, "// @ nopanic\nfunc F() {}"},
		{"raw", outRaw, "// @ raw `x`\nfunc F() {}"},
		{"fold", outSteps, "type T struct{ n int }\nfunc F(t *T) {\n\t// @ fold own(t)\n\tt.n = 1\n}"},
		{"assume", outSteps, "func F(n int) {\n\t// @ assume n > 0\n\t_ = n\n}"},
		{"pure", outSteps, "// @ pure\nfunc F() int { return 1 }"},
		{"own helper in a rule", outHelper, "// @ ensures result == twice(n)\nfunc F(n int) int { return n }"},
		{"ghost block", outHelper, "/*@ pred own(t *T) { acc(t.n) } @*/\ntype T struct{ n int }"},
		{"library model", outModel, "// @ use avl/tree\nfunc F() {}"},
		{"callback promise", outCallback, "// @ requires f is pure\nfunc F(n int) {}"},
		{"quantified object", outRuleForm, "type T struct{ n int }\n// @ requires forall t *T :: t.n > 0\nfunc F(t *T) {}"},
		{"unknown rule word", outRuleForm, "// @ modifies x\nfunc F() {}"},
		{"function literal in a rule", outRuleForm, "// @ ensures func() bool { return true }()\nfunc F() {}"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if out := rangeNames(outsideOf(t, rangeSource(c.src))); !slices.Contains(out, c.want) {
				t.Errorf("got %q, want %q", out, c.want)
			}
		})
	}
}

func TestRangeHolders(t *testing.T) {
	const decls = "type P struct{ k int }\nvar gp, gq *P\ntype N struct{ next *N; n int }\ntype B struct{ n *N; l []*N; m []int }\nvar g *N\nvar gb = &B{}\n"
	for name, src := range map[string]string{
		"keeps a parameter":         "func F(n *N) { g = n }",
		"keeps a lent list":         "func F(b *B, l []int) { b.m = l }",
		"keeps part of a parameter": "func F(n *N) { g = n.next }",
		"gives what is kept":        "func F() *N { return g }",
		"keeps and gives":           "func F() *N { n := &N{}; g = n; return n }",
		"keeps twice":               "func F() { n := &N{}; g = n; gb.n = n }",
		"a local in a list":         "func F(b *B) { n := &N{}; b.l = append(b.l, n) }",
		"two names, one given":      "func F() *N { a := &N{}; b := a; g = a; return b }",
		"keeps in a loop":           "func F(b *B) { n := &N{}; for i := 0; i < 3; i++ { b.l = append(b.l, n) } }",
		"two names":                 "func F() { a := &N{}; b := a; g = b }",
		"through a call":            "func id(n *N) *N { return n }\nfunc F(n *N) { g = id(n) }",
		"in a literal":              "func F(n *N) *B { return &B{n: n} }",
		"a part of a list":          "func F(b *B) []int { return gb.m[1:] }",
		"append to another's":       "func F(b *B) { b.m = append(gb.m, 1) }",
		"elements of another list":  "func F(b *B, l []*N) { b.l = append(b.l, l...) }",
		"an element of a list":      "func F(l []*N) { for _, n := range l { g = n } }",
		"a named result":            "func F() (n *N) { n = g; return }",
		"a local of it":             "func F() *N { n := g; return n }",
		"a shared start":            "var h = g",
		"an exported object":        "var G = &N{}",
		"an address, twice":         "func F() { var p P; gp = &p; gq = &p }",
		"an address, and given":     "func F() *P { var p P; gp = &p; return &p }",
		"a call's result":           "func id(n *N) *N { return n }\nfunc F() { n := &N{}; g = id(n); gb.n = n }",
		"given twice":               "func F() (*N, *N) { n := &N{}; return n, n }",
		"a lent one given twice":    "func F(n *N) (*N, *N) { return n, n }",
		"both named results":        "func F() (a, b *N) { n := &N{}; a, b = n, n; return }",
		"two parts of a list":       "func F() { l := []int{1, 2, 3}; gb.m = l[:2]; gb = &B{m: l[1:]} }",
		"two parts of an array":     "func F() { var a [3]int; gb.m = a[:2]; gb = &B{m: a[1:]} }",
		"two local literals":        "func F() int { m := []int{1}; a := &B{m: m}; b := &B{m: m}; return len(a.m) + len(b.m) }",
		"two elements":              "func F() int { n := &N{}; l := []*N{n}; l = append(l, n); return len(l) }",
		"two map keys":              "func F() int { n := &N{}; m := map[int]*N{1: n}; m[2] = n; return len(m) }",
		"a field in a literal":      "func F() int { b := &B{m: gb.m}; return len(b.m) }",
		"a lent one in a literal":   "func F(n *N) int { b := &B{n: n}; return b.n.n }",
		"a copied struct":           "func F() *N { b := *gb; return b.n }",
		"a local's copy":            "func F() { b := *gb; b.n.n = 1 }",
		"a literal in a loop":       "func F() int { n := &N{}; k := 0; for i := 0; i < 2; i++ { b := &B{n: n}; k += b.n.n }; return k }",
		"a literal and given":       "func F() (*B, *N) { n := &N{}; return &B{n: n}, n }",
		"copied pointers":           "func F() int { l := make([]*N, 1); copy(l, gb.l); return len(l) }",
		"appended pointers":         "func F() int { l := append([]*N{}, gb.l...); return len(l) }",
		"through a method":          "func (n *N) self() *N { return n }\nfunc F() { n := &N{}; g = n; gb.n = n.self() }",
		"a method's own variable":   "var gv P\nfunc (p *P) self() *P { return p }\nfunc F() *P { return gv.self() }",
		"a variable's address":      "var gv P\nfunc F() *P { return &gv }",
		"a list's conversion":       "type L []int\nvar gl L\nfunc F() { l := []int{1}; gb.m = l; gl = L(l) }",
		"a list, added to":          "func F() { l := make([]int, 1, 4); gb.m = l; gb = &B{m: append(l, 3)} }",
		"a dropped append":          "func F(n *N) { x := []*N{nil}; _ = append(x[:0], n); gb.l = x }",
		"a second local struct":     "func F() int { b := B{m: []int{1}}; c := b; c.m[0] = 5; return b.m[0] }",
		"a struct kept":             "var kept B\nfunc F() int { b := B{m: []int{1}}; kept = b; b.m[0] = 5; return kept.m[0] }",
		"a struct handed over":      "func set(b B) { b.m[0] = 5 }\nfunc F() int { b := B{m: []int{1}}; set(b); return b.m[0] }",
		"a struct's method":         "func (b B) set() { b.m[0] = 5 }\nfunc F() int { b := B{m: []int{1}}; b.set(); return b.m[0] }",
		"a struct in a list":        "func F() int { b := B{m: []int{1}}; l := append([]B{}, b); l[0].m[0] = 5; return b.m[0] }",
		"a struct behind a pointer": "func F() int { b := &B{m: []int{1}}; c := *b; c.m[0] = 5; return b.m[0] }",
		"a list a call makes":       "func list(l ...*N) []*N { return l }\nfunc F() { n := &N{}; gb.l = list(n, n) }",
		"parts a call lists":        "func rows(l ...[]int) int { return len(l) }\nfunc F() int { l := []int{1, 2}; return rows(l[:1], l[1:]) }",
		"a call's result, looped":   "func id(n *N) *N { return n }\nfunc F() { l := make([]*N, 2); n := &N{}; for i := 0; i < 2; i++ { m := id(n); l[i] = m } }",
		"a place that moves":        "var gl [][]int\nfunc next() int { gb.m = nil; return 0 }\nfunc F() { gl[next()] = append(gl[next()], 5) }",
		"a place a call moves":      "var gl [][]int\nfunc (p *P) bump() int { p.k++; return p.k }\nfunc F(p *P) { _, gl[p.k] = p.bump(), gl[p.k][:1] }",
		"a local a call moves":      "var gl [][]int\nfunc bump(k *int) int { *k++; return *k }\nfunc F() { k := 0; _, gl[k] = bump(&k), gl[k][:1] }",
		"a place copy moves":        "var gl [][]int\nfunc F(a, b []int) { _, gl[a[0]] = copy(a, b), gl[a[0]][:1] }",
		"a place append moves":      "var gl [][]int\nfunc F(a []int) { a, gl[a[0]] = append(a[:0], 1), gl[a[0]][:1] }",
		"a place a struct moves":    "type S struct{ i int }\nvar gl [][]int\nfunc F(s, t []S) { _, gl[s[0].i] = copy(s, t), gl[s[0].i][:1] }",
		"a place an array moves":    "var gl [][]int\nfunc F(b []int) { var a [2]int; _, gl[a[0]] = copy(a[:], b), gl[a[0]][:1] }",
		"a place a pointer moves":   "var gl [][]int\nfunc F(a, b []int) { p := &a[0]; _, gl[*p] = copy(a, b), gl[*p][:1] }",
		"two pointers, a loop":      "func F() int { var p *P; var a P; for i := 0; i < 2; i++ { q := &a; p = q }; return p.k }",
		"through its pointer":       "func F() { var l []int; p := &l; gb.m = l; q := *p; q[0] = 7 }",
		"read through a pointer":    "func F() { var l []int; p := &l; gb.m = *p }",
		"a grown list, old one too": "func F() int { a := []*N{{}}; b := append(a, &N{}); return len(a) + len(b) }",
		"a grown list of structs":   "func F() int { a := []B{{}}; b := append(a, B{}); return len(a) + len(b) }",
		"a lent list grown":         "func F(a []*N) []*N { return append(a, &N{}) }",
		"a lent list grown inside":  "func F(a []*N) int { a = append(a, &N{}); return len(a) }",
		"a grown list, second name": "func F() int { a := []*N{{}}; b := a; a = append(a, &N{}); return len(a) + len(b) }",
		"a grown list, part named":  "func F() int { a := []*N{{}}; b := a[:1]; a = append(a, &N{}); return len(a) + len(b) }",
		"grown beside its name":     "func F() int { a := []*N{{}}; var b []*N; a, b = append(a, &N{}), a; return len(a) + len(b) }",
		"grown in a loop, named":    "func F() int { a, k := []*N{}, 0; var b []*N; for i := 0; i < 3; i++ { a = append(a, &N{}); k += len(b); b = a }; return k }",
		"a kept list grown outside": "func F() { a := gb.l; a = append(a, &N{}); gb.l = a }",
		"a kept list, named, grown": "func F() int { a := gb.l; gb.l = append(gb.l, &N{}); return len(a) }",
		"a grown list in a part":    "func F() { a := []*M{{}}; a = append(a, &M{l: a}) }\ntype M struct{ l []*M }",
		"a value method":            "func (b B) set() { b.m[0] = 5 }\nfunc F() int { b := &B{m: []int{1}}; b.set(); return b.m[0] }",
		"a value method of a part":  "type O struct{ b *B }\nfunc (b B) set() { b.m[0] = 5 }\nfunc F(o *O) { o.b.set() }",
		"a start's copy":            "var ga = []*N{{n: 1}}\nvar gc = len(append([]*N{}, ga...))",
		"a start's literal":         "var gc = len(append([][]int{{1}}, gb.m))",
		"a start's call":            "func count(l ...*N) int { return len(l) }\nvar gc = count(g, g)",
		"a start's value method":    "func (b B) set() int { b.m[0] = 5; return 1 }\nvar gc = gb.set()",
		"an array's list":           "var ga [3]int\nfunc F() { gb.m = ga[:] }",
		"an array's list, given":    "var ga [3]int\nfunc F() []int { return ga[:] }",
		"an array's list at start":  "var ga [3]int\nvar gl = ga[:]",
	} {
		t.Run(name, func(t *testing.T) {
			if out := rangeNames(outsideOf(t, rangeSource(decls+src))); !slices.Contains(out, outHolders) {
				t.Errorf("got %q, want %q", out, outHolders)
			}
		})
	}
	for name, src := range map[string]string{
		"gives a local struct":  "func F() B { b := B{}; b.m = []int{1}; return b }",
		"hands over a new one":  "func sum(b B) int { return len(b.m) }\nfunc F() int { return sum(B{m: []int{1}}) }",
		"copies plain structs":  "func F() int { p := P{k: 1}; q := p; q.k = 2; return p.k }",
		"lists two new ones":    "func count(l ...*N) int { return len(l) }\nfunc F() int { return count(&N{}, &N{}) }",
		"keeps a new one":       "func F() { n := &N{n: 1}; g = n }",
		"gives a new one":       "func F() *N { n := &N{}; n.n = 2; return n }",
		"gives a lent one":      "func F(n *N) *N { return n }",
		"reads through a name":  "func F() int { n := g; return n.n }",
		"grows its own list":    "func F(b *B) { b.l = append(b.l, &N{}) }",
		"a new one each round":  "func F(b *B) { for i := 0; i < 3; i++ { b.l = append(b.l, &N{n: i}) } }",
		"cuts its own list":     "func F(b *B) { b.m = b.m[:0] }",
		"nil":                   "func F() { g = nil }",
		"an address":            "func F() { var p P; gp = &p }",
		"gives an address":      "func F() *P { p := P{}; p.k = 2; return &p }",
		"one of two":            "func F(c bool, a, b *N) *N { if c { return a }; return b }",
		"two new ones":          "func F() (*N, *N) { return &N{}, &N{} }",
		"a part of a new list":  "func F() { l := []int{1, 2}; gb.m = l[:1] }",
		"a name beside":         "func F() int { l := []int{1}; b := &B{m: l}; b.m[0] = 2; return l[0] }",
		"a walk":                "func F() int { k := 0; for n := g; n != nil; n = n.next { k += n.n }; return k }",
		"its own method":        "var gv P\nfunc (p *P) n() int { return p.k }\nfunc F() int { var p P; return gv.n() + p.n() }",
		"own helper":            "func mk() *N { return &N{} }\nfunc F() { g = mk() }",
		"a call beside":         "func mk() *N { return &N{} }\nfunc F(b *B, i int) { b.l = append(b.l, mk()); b.l[i], b.n = mk(), mk() }",
		"a field as an index":   "type R struct{ i int; rows [][]int }\nfunc F(r *R) { r.rows[r.i] = append(r.rows[r.i], 1) }",
		"a list in a struct":    "type S struct{ n int; l []int }\nfunc F(s []S) { s[0].l = append(s[0].l, 1) }",
		"a list made by adding": "func F(k int) []*N { var l []*N; for i := 0; i < k; i++ { l = append(l, &N{n: i}) }; return l }",
		"made, grown and kept":  "func F() { l := make([]*N, 0, 1); l = append(l, &N{}, &N{}); l = append(l, &N{}); gb.l = l }",
		"grown twice at once":   "func F() []*N { var l []*N; l = append(append(l, &N{}), &N{}); return l }",
		"grown in each round":   "func F() { for i := 0; i < 2; i++ { l := []*N{}; l = append(l, &N{}); gb.l = l } }",
		"a pointer to it":       "func F() int { l := []int{1}; p := &l; *p = append(*p, 2); *p = (*p)[1:]; return len(l) }",
		"a round's own":         "func F() int { var p *int; for i := 0; i < 3; i++ { if i == 1 { p = &i } }; return *p }",
		"a field's address":     "func F() int { a := &P{}; p, q := &a.k, &a.k; *p = 1; return *q }",
		"plain values grown":    "func F(a []int) []int { b := append(a, 1); return b }",
		"a plain value method":  "func (p P) n() int { return p.k }\nfunc F(p *P) int { return p.n() + gp.n() }",
		"a plain start":         "func mk(k int) *N { return &N{n: k} }\nvar gc = mk(2)\nvar gd = []*N{mk(1), {n: 3}}\nvar ge = len(gd)",
		"a list of an array":    "func F() int { var a [3]int; l := a[:2]; l[0] = 1; return a[0] }",
	} {
		t.Run(name, func(t *testing.T) {
			if out := outsideOf(t, rangeSource(decls+src)); len(out) > 0 {
				t.Errorf("outside: %q", out)
			}
		})
	}
}

// A sibling that is another version of the file, or of another package, is not
// part of the program; one that adds to it is.
func TestRangeSiblings(t *testing.T) {
	const a = "package prog\n\nfunc F() int { return G() }\n"
	if out := outsideOf(t, a, "package prog\n\nfunc G() int { return 1 }\n", "package prog\n\nfunc F() int { return \"\" }\n"); len(out) > 0 {
		t.Errorf("another version of a file counts: %q", out)
	}
	if out := outsideOf(t, a, "package prog\n\nfunc G() int { return 1 }\n", "package other\n\nfunc F(f func()) {}\n"); len(out) > 0 {
		t.Errorf("another package counts: %q", out)
	}
	if out := outsideOf(t, a, "package prog\n\nvar f func()\n\nfunc G() int { return 1 }\n"); !slices.Contains(rangeNames(out), outFuncValue) {
		t.Errorf("the sibling's function value is not seen: %q", out)
	}
	if out := outsideOf(t, "package prog\n\nfunc F() int { return 1 }\n", "package prog\n\nfunc G() {}\n", "package prog\n\nfunc G() {}\n"); len(out) > 0 {
		t.Errorf("files of other programs count: %q", out)
	}
	for _, rule := range []string{"// @ invariant x >= 0", "// @ invariant\tx >= 0", "// @ invariant\n// @   x >= 0", "//@invariant(x >= 0)"} {
		if out := outsideOf(t, a, "package prog\n\n"+rule+"\nvar x = 1\n\nfunc G() int { return x }\n"); !slices.Contains(rangeNames(out), outSibling) {
			t.Errorf("the sibling's rule %q is not seen: %q", rule, out)
		}
	}
	if out := outsideOf(t, a); !slices.Contains(rangeNames(out), outUntyped) {
		t.Errorf("a missing function is not seen: %q", out)
	}
}

func TestRangeNoSource(t *testing.T) {
	if out := (&translator{}).outsideRange(""); !slices.Equal(out, []string{outUntyped}) {
		t.Errorf("no source: %q", out)
	}
}

// What we ship as proved has to be a program the chain takes.
func TestVerifiedExamplesTyped(t *testing.T) {
	files, _ := filepath.Glob("examples/verified/*/*.gno")
	realms, _ := filepath.Glob("examples/verified/realms/*/*.gno")
	inside := 0
	for _, f := range append(files, realms...) {
		if strings.Contains(f, "broken_") || strings.HasSuffix(f, "_test.gno") || strings.HasSuffix(f, ".spec.gno") {
			continue
		}
		out := rangeOf(t, f)
		if slices.Contains(rangeNames(out), outUntyped) {
			t.Errorf("%s: %q", f, out)
		}
		if len(out) == 0 {
			inside++
		}
	}
	if inside != 6 {
		t.Errorf("%d examples inside the tested range, want 6", inside)
	}
}

func TestRangeVerdicts(t *testing.T) {
	in := verdictRecord{Backend: backendStatusVerified, Filter: "full", FunctionsSeen: 2, FunctionsChecked: 2, ViperScanned: true, ProbesRun: true, ContractsProbe: probePass, BodiesProbe: probePass, OutsideRange: []string{}}
	out := in
	out.OutsideRange = []string{"floats (a.gno:3)", "function values (b.gno:9)"}
	for _, c := range []struct {
		name, got, want string
	}{
		{"text inside", in.textLine(), "verified 2 functions"},
		{"text", out.textLine(), "conditional 2 functions (outside the tested range: floats, function values)"},
		{"json inside", in.jsonVerdict(), "verified"},
		{"json", out.jsonVerdict(), "conditional"},
		{"line inside", in.rangeLine(), ""},
		{"line", out.rangeLine(), "OUTSIDE THE TESTED RANGE (proved like the rest, by a part of this tool that is less tested): floats (a.gno:3), function values (b.gno:9)"},
	} {
		if c.got != c.want {
			t.Errorf("%s: %q, want %q", c.name, c.got, c.want)
		}
	}
	if g, _ := out.grade(); g != gradeConditional {
		t.Errorf("grade %q", g)
	}
	if out.exitCode() != 0 {
		t.Errorf("exit %d", out.exitCode())
	}
	if v, why := out.certVerdict(); v == verdictProved || !strings.Contains(why, "outside the tested range: floats, function values") {
		t.Errorf("certificate: %s (%s)", v, why)
	}
	var rep jsonReport
	out.applyToJSONReport(&rep)
	rep.Verdict = out.jsonVerdict()
	if back := verdictRecordFromJSON(rep); back.exitCode() != 0 || back.jsonVerdict() != "conditional" {
		t.Errorf("read back: exit %d, %s", back.exitCode(), back.jsonVerdict())
	}
	fail := out
	fail.Backend = backendStatusFailed
	if s := fail.textLine() + fail.rangeLine() + fail.jsonVerdict(); strings.Contains(s, "conditional") || strings.Contains(s, "OUTSIDE") {
		t.Errorf("a failed run says %q", s)
	}
}

// A certificate from before there was a range is compared without it.
func TestRangeInOldRecord(t *testing.T) {
	old, now := certResult{}, certResult{OutsideRange: []string{"floats (a.gno:3)"}}
	if d := compareResults(old, now, nil); len(d) > 0 {
		t.Errorf("an old record differs: %q", d)
	}
	recorded := certResult{OutsideRange: []string{}}
	if d := compareResults(recorded, now, nil); len(d) != 1 || !strings.HasPrefix(d[0], "outsideRange: ") {
		t.Errorf("a changed range is not seen: %q", d)
	}
}

// A library of the project's own, under a shipped name, is no tested model.
func TestRangeReplacedLibrary(t *testing.T) {
	src := "// @ use \"std/strings\"\npackage prog\n\nimport \"strings\"\n\n// @ ensures result == strings.Contains(s, \"a\")\nfunc F(s string) bool { return strings.Contains(s, \"a\") }\n"
	if out := outsideOf(t, src); len(out) != 0 {
		t.Fatalf("outside: %q", out)
	}
	was := userSpeclib
	t.Cleanup(func() { userSpeclib = was })
	userSpeclib = t.TempDir()
	if err := os.MkdirAll(filepath.Join(userSpeclib, "std"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(userSpeclib, "std", "strings.spec"), []byte("assume pure func strings.Contains(s string, substr string) bool\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out := outsideOf(t, src); len(out) != 1 || !strings.HasPrefix(out[0], outModel) {
		t.Errorf("%q, want %q", out, outModel)
	}
}

// TestOneSecondName: what a local names may get one more name or holder. Every
// pair of ways to take one, one after the other or from the same local.
func TestOneSecondName(t *testing.T) {
	const decls = `type T struct{ n int }
type P *T
type L []int
var gp *T
var gl []int
func (t *T) me() *T { return t }
func same(p *T) *T { return p }
func again(p *T) *T { return same(p) }
func either(a, b *T) *T { if a.n > 0 { return a }; return b }
func list(l []int) []int { return l[:1] }
`
	ways := map[string]map[string]string{
		"p := &T{}": {
			"plain": "X", "brackets": "(X)", "converted": "P(X)", "twice": "P(P(X))", "method": "(*T)(X).me()", "call": "same(X)",
			"call of a call": "again(X)", "one of two": "either(&T{}, X)", "call, converted": "P(same(X))",
		},
		"p := []int{1, 2}": {"plain": "X", "converted": "L(X)", "cut": "X[:1]", "all": "X[:]", "call": "list(X)", "cut, converted": "L(X[1:])"},
	}
	ways["var p T"] = map[string]string{"pointer": "&X", "brackets": "(&(X))", "converted": "P(&X)", "method": "X.me()", "call": "same(&X)", "one of two": "either(&T{}, &X)"}
	keep := map[string]string{"p := &T{}": "gp", "p := []int{1, 2}": "gl", "var p T": "gp"}
	for made, ways := range ways {
		for one, a := range ways {
			put := func(way, x string) string { return strings.ReplaceAll(way, "X", x) }
			if got := outsideOf(t, rangeSource(decls+"func F() {\n\t"+made+"\n\tq := "+put(a, "p")+"\n\t_ = q\n}\n")); len(got) > 0 {
				t.Errorf("%s, %s, one second name: outside: %v", made, one, got)
			}
			for two, b := range ways {
				next := put(b, "q")
				if made == "var p T" { // q is a pointer
					next = strings.ReplaceAll(strings.ReplaceAll(strings.ReplaceAll(next, "q.me()", "(*T)(q).me()"), "&(q)", "q"), "&q", "q")
				}
				for how, body := range map[string]string{
					"a chain": "q := " + put(a, "p") + "; r := " + next + "; _ = r",
					"both":    "q := " + put(a, "p") + "; r := " + put(b, "p") + "; _ = q; _ = r",
					"kept":    keep[made] + " = " + put(a, "p") + "; r := " + put(b, "p") + "; _ = r",
				} {
					if got := rangeNames(outsideOf(t, rangeSource(decls+"func F() {\n\t"+made+"\n\t"+strings.ReplaceAll(body, "; ", "\n\t")+"\n}\n"))); !slices.Equal(got, []string{outHolders}) {
						t.Errorf("%s, %s and %s, %s: inside: %v", made, one, two, how, got)
					}
				}
			}
		}
	}
}
