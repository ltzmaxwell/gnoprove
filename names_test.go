package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

// A program may reuse the name of a built-in, or of a package function,
// variable or import. Spelling the reused name differently must not change
// what is emitted or refused: each case is translated with its marked (§)
// names as written, and again with fresh ones.
var shadowCases = []struct {
	name string
	lib  string // a /p/ package, imported as lib
	own  string // the realm under proof
}{
	{"write_through_own_cap", `
func §cap(b *Box) *Box { return b }
func Write(b *Box) { §cap(b).V = 9 }
`, `func Bug(cur realm) { lib.Write(other.Held) }`},
	{"write_through_own_cap_alias", `
func §cap(b *Box) *Box { return b }
func Write(b *Box) {
	p := §cap(b)
	p.V = 9
}
`, `func Bug(cur realm) { lib.Write(other.Held) }`},
	{"write_by_function_parameter_len", `
func Write(b *Box, §len func(*Box)) { §len(b) }
`, `func Bug(cur realm) { lib.Write(other.Held, func(x *lib.Box) { x.V = 9 }) }`},
	{"write_second_argument_of_clear", `
func Write(b *Box, §clear func(x, y *Box)) { §clear(nil, b) }
`, `func Bug(cur realm) { lib.Write(other.Held, func(x, y *lib.Box) { y.V = 9 }) }`},
	{"frozen_state_through_own_cap", `
func §cap(b *Box) *Box { return b }
func Write() { §cap(G).V = 9 }
`, `func Bug(cur realm) { lib.Write() }`},
	{"frozen_state_second_argument_of_copy", `
func Write(§copy func(x, y *Box)) { §copy(nil, G) }
`, `func Bug(cur realm) { lib.Write(func(x, y *lib.Box) { y.V = 9 }) }`},
	{"frozen_state_own_delete", `
func §delete(a, b *Box) { b.V = 9 }
func Write() { §delete(nil, G) }
`, `func Bug(cur realm) { lib.Write() }`},
	{"own_append_in_range", "", `
func §append(s []int, v int) []int { return []int{v, v} }

func Bug() int {
	s := []int{1, 2}
	r := 0
	for _, v := range s {
		s = §append(s, 7)
		r = v
	}
	return r
}`},
	{"own_len_writes_in_range", "", `
func §len(s []int) int {
	s[0] = 9
	return 0
}

func Bug() int {
	s := []int{1, 2}
	r := 0
	for i := 0; i < 2; i++ {
		s = append(s, 7)
		r = §len(s)
	}
	for _, v := range s {
		s = append(s, §len(s))
		r = v
	}
	return r
}`},
	{"own_len_loop_bound", "", `
func §len(s []int) int { return 5 }

func Bug(s []int) int {
	n := 0
	for i := 0; i < §len(s); i++ {
		n++
	}
	return n
}`},
	{"own_append_in_closure", "", `
func §append(s []int, v int) []int { return s }

func Bug() int {
	s := []int{1}
	f := func() { s = §append(s, 2) }
	f()
	return s[0]
}`},
	{"realm_value_through_own_cap", "", `
type Keep struct{ R *realm }

var saved = &Keep{}

func §cap(k *Keep) *Keep { return k }

func keep(r realm, k *Keep) { §cap(k).R = &r }

func Bug(cur realm) { keep(cur, saved) }`},
	{"own_nil_function_slot", "", `
type Slot struct{ F func(int) int }

func §nil(x int) int { panic("no") }

var hold = &Slot{F: §nil}

func Bug() int { return hold.F(1) }`},
	{"parameter_named_panic", "", `
// @ ensures res0 == 42
func Bug(§panic func(string)) int {
	§panic("x")
	return 1
}`},
	{"variable_named_panic", "", `
var §panic = func(s string) {}

// @ ensures res0 == 42
func Bug() int {
	§panic("x")
	return 1
}`},
	{"local_named_panic", "", `
// @ ensures res0 == 42
func Bug() int {
	§panic := func(s string) {}
	§panic("x")
	return 1
}`},
	{"parameter_named_print", "", `
var n int

// @ ensures n == old(n)
func Bug(§print func(int)) {
	§print(n)
}`},
	{"parameter_named_println_writes_argument", "", `
type Box struct{ V int }

// @ requires b != nil && acc(b.V) && b.V == 1
// @ ensures acc(b.V) && b.V == 1
func Bug(b *Box, §println func(*Box)) {
	§println(b)
}`},
	{"local_cross", "", `
func take(r realm) int { return 1 }

func Bug(cur realm, §cross func(r realm) realm) int { return take(§cross(cur)) }`},
	// Reused names of the package's own functions, variables and imports.
	{"parameter_over_function", "", `
// @ ensures res0 == 1
func step(x int) int { return 1 }

// @ ensures res0 == 1
func Bug(§step func(int) int) int { return §step(0) }`},
	{"local_over_function", "", `
// @ ensures res0 == 1
func step(x int) int { return 1 }

// @ ensures res0 == 1
func Bug() int {
	§step := func(x int) int { return 2 }
	return §step(0)
}`},
	{"parameter_over_pure_function", "", `
// @ pure
func step(x int) int { return 1 }

// @ ensures res0 == 1
func Bug(§step func(int) int) int { return §step(0) }`},
	{"nopanic_parameter_over_function", "", `
// @ nopanic
func step(x int) int { return 1 }

// @ nopanic
func Bug(§step func(int) int) int { return §step(0) }`},
	{"crossing_parameter_over_function", "", `
func enter(cur realm) {}

func Bug(cur realm, §enter func(cur realm)) { §enter(cur) }`},
	{"realm_value_to_parameter_over_function", "", `
func quiet(x any) {}

func Bug(cur realm, §quiet func(x any)) { §quiet(cur) }`},
	{"global_write_through_parameter_over_function", "", `
var n int

func quiet() {}

// @ ensures n == old(n)
func Bug(§quiet func()) { §quiet() }`},
	{"local_over_slice_variable", "", `
var xs = []int{1, 2}

func Bug() int {
	§xs := []int{3}
	§xs[0] = 5
	return §xs[0]
}`},
	{"local_over_pointer_variable", "", `
type Box struct{ V int }

var hold = &Box{V: 1}

func Bug(§hold *Box) int {
	§hold.V = 5
	return §hold.V
}`},
	{"parameter_over_import", `
func (b *Box) Write() { b.V = 9 }
func Write() {}
`, `
type Own struct{ F func() }

func Bug(cur realm, §lib *Own) { §lib.F() }

var keep = lib.G`},
	{"write_by_parameter_over_function", `
func quiet(b *Box) {}
func Write(b *Box, §quiet func(*Box)) { §quiet(b) }
`, `func Bug(cur realm, f func(*lib.Box)) { lib.Write(other.Held, f) }`},
	{"write_by_local_over_function", `
func quiet(b *Box) {}
func Write(b *Box) {
	§quiet := func(x *Box) { x.V = 9 }
	§quiet(b)
}
`, `func Bug(cur realm) { lib.Write(other.Held) }`},
	{"frozen_state_by_parameter_over_function", `
func quiet(b *Box) {}
func Write(§quiet func(*Box)) { §quiet(G) }
`, `func Bug(cur realm, f func(*lib.Box)) { lib.Write(f) }`},
	{"frozen_state_by_local_over_function", `
func quiet(b *Box) {}
func Write() {
	§quiet := func(x *Box) { x.V = 9 }
	§quiet(G)
}
`, `func Bug(cur realm) { lib.Write() }`},
	{"frozen_state_returned_by_local_over_function", `
func fresh() *Box { return &Box{} }
func Get() *Box {
	§fresh := func() *Box { return G }
	return §fresh()
}
`, `func Bug(cur realm) { lib.Get().V = 9 }`},
	{"closure_writes_by_local_over_function", `
func quiet(b *Box) {}
func Write(b *Box) func() {
	§quiet := func(x *Box) { x.V = 9 }
	return func() { §quiet(b) }
}
`, `func Bug(cur realm) { lib.Write(other.Held)() }`},
	// Reused names of built-in types.
	{"own_type_address", "", `
type §address struct{ p *int }

// @ requires a.p != nil && acc(*a.p)
func Bug(a §address, f func()) int {
	f()
	return *a.p
}`},
	{"own_type_realm", "", `
type §realm struct{ n *int }

var kept §realm

func Bug(r §realm) { kept = r }`},
	{"own_type_string", "", `
type §string []int

func Bug(s §string) int {
	s[0] = 5
	return len(s)
}`},
	{"own_type_int", "", `
type §int struct{ v int64 }

func Bug(n *§int) { n.v = 5 }`},
	{"own_type_error", "", `
type §error struct{ msg *int }

func Bug(e §error) bool { return e.msg == nil }`},
	{"own_type_any", "", `
type §any struct{ n int }

func Bug(a §any) int { return a.n }`},
	{"own_type_byte", "", `
type §byte int

func Bug(a §byte) §byte { return a + 300 }`},
	{"own_type_uint8_conversion", "", `
type §uint8 int

// @ ensures int(res0) == 300
func Bug() §uint8 { return §uint8(300) }`},
	{"own_true", "", `
const §true = 1 > 2

// @ ensures res0
func Bug() bool { return §true }`},
	{"local_true", "", `
// @ ensures res0
func Bug() bool {
	§true := false
	return §true
}`},
	{"local_nil", "", `
// @ requires p != nil
// @ ensures !res0
func Bug(p *int) bool {
	§nil := p
	return p == §nil
}`},
	{"own_min", "", `
func §min(a, b int) int { return 7 }

// @ ensures res0 == 1
func Bug() int { return §min(1, 2) }`},
	{"own_new", "", `
var held = 3

func §new(n int) *int { return &held }

func Bug() { *§new(1) = 4 }`},
	{"own_copy", "", `
func §copy(a, b []int) int { b[0] = 9; return 0 }

func Bug(a, b []int) int { §copy(a, b); return b[0] }`},
	{"own_delete", "", `
func §delete(m map[string]int, k string) { m[k] = 1 }

func Bug(m map[string]int) int { §delete(m, "x"); return m["x"] }`},
	{"local_recover", "", `
func Bug() (n int) {
	§recover := func() any { return nil }
	defer func() { §recover() }()
	panic("x")
}`},
}

const shadowLibHead = `// PKGPATH: gno.land/p/test/shadowlib
package shadowlib

type Box struct{ V int }

var G = &Box{V: 1}
`

func translateShadowCase(t *testing.T, lib, own string) (string, string) {
	t.Helper()
	imports := ""
	if lib != "" {
		imports = "import lib \"gno.land/p/test/shadowlib\"\n"
		if strings.Contains(own, "other.") {
			imports += "import other \"gno.land/r/test/shadowother\"\n"
		}
	}
	dir := setupRealmsTempDir(t, map[string]string{
		"lib.gno": shadowLibHead + lib,
		"other.gno": `// PKGPATH: gno.land/r/test/shadowother
package shadowother

import lib "gno.land/p/test/shadowlib"

var Held = &lib.Box{V: 1}
`,
		"v.gno": "// PKGPATH: gno.land/r/test/shadowv\npackage shadowv\n\n" + imports + own + "\n",
	})
	vpr, tr, err := translatePackage([]string{filepath.Join(dir, "v.gno")}, false)
	if err != nil {
		t.Fatal(err)
	}
	return vpr, strings.Join(tr.refusals(), "\n")
}

// ownWordCases give true, false or nil another meaning, which is refused.
var ownWordCases = map[string]bool{
	"own_nil_function_slot": true,
	"own_true":              true,
	"local_true":            true,
	"local_nil":             true,
}

var reused = regexp.MustCompile(`§(\w+)`)

func TestReusedNameMeansItsDeclaration(t *testing.T) {
	for _, c := range shadowCases {
		t.Run(c.name, func(t *testing.T) {
			as := func(s, prefix string) string { return strings.ReplaceAll(s, "§", prefix) }
			back := func(s string) string { return strings.ReplaceAll(s, "zq", "") }
			gotV, gotR := translateShadowCase(t, as(c.lib, ""), as(c.own, ""))
			wantV, wantR := translateShadowCase(t, as(c.lib, "zq"), as(c.own, "zq"))
			// A reused name may get a "_g", "_l" or "_s" ending in the Viper.
			for _, m := range reused.FindAllStringSubmatch(c.lib+c.own, -1) {
				ending := regexp.MustCompile(`\b` + m[1] + `_[gls]\b`)
				gotV, gotR = ending.ReplaceAllString(gotV, m[1]), ending.ReplaceAllString(gotR, m[1])
			}
			if ownWordCases[c.name] {
				if !strings.Contains(gotR, "a meaning of its own here") {
					t.Errorf("not refused: %s", gotR)
				}
				return
			}
			if gotR != back(wantR) {
				t.Errorf("refusals differ\nas written: %s\nrenamed:    %s", gotR, back(wantR))
			}
			if gotV != back(wantV) {
				t.Errorf("emitted Viper differs:\n%s", firstLineDiff(gotV, back(wantV)))
			}
		})
	}
}

func firstLineDiff(a, b string) string {
	x, y := strings.Split(a, "\n"), strings.Split(b, "\n")
	for i := 0; i < len(x) && i < len(y); i++ {
		if x[i] != y[i] {
			return "as written: " + x[i] + "\nrenamed:    " + y[i]
		}
	}
	return "one is a prefix of the other"
}

// A _test.gno or _filetest.gno file is not type-checked with the package, so
// nothing says what panic is there: refuse instead of trusting the spelling.
func TestUnresolvedCallNameIsRefused(t *testing.T) {
	for _, name := range []string{"a_test.gno", "a_filetest.gno"} {
		p := filepath.Join(t.TempDir(), name)
		src := "package main\n\nfunc Bug() int {\n\tpanic(\"x\")\n\treturn 1\n}\n"
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(tr.refusals(), "\n"); !strings.Contains(got, "calling panic is unsupported") {
			t.Errorf("%s: not refused: %s", name, got)
		}
		if strings.Contains(vpr, "assume false // panic") {
			t.Errorf("%s: an unresolved panic still ends the path", name)
		}
	}
}

// ruleNameCases: one name for two things. want is in the refusal, or, where
// nothing is refused, in the Viper.
var ruleNameCases = map[string]struct{ src, want string }{
	"constant hidden by a loop variable": {"const k = 7\n\nfunc F() {\n\tfor k := 0; k < 3; k++ {\n\t\t// @ assert k == 7\n\t}\n}\n", "both declare k"},
	"constant hidden by a local":         {"const k = 7\n\nfunc F() {\n\tif k := 0; k == 0 {\n\t\t// @ assert k == 0\n\t\t_ = k\n\t}\n}\n", "both declare k"},
	"function hidden by a local":         {"// @ pure\nfunc two(n int) int { return n + n }\n\nfunc F() int {\n\ttwo := func(n int) int { return 3 }\n\t// @ assert two(1) == 2\n\treturn two(1)\n}\n", "two is also a variable of this function"},
	"function hidden by a parameter":     {"// @ pure\nfunc two(n int) int { return n + n }\n\n// @ ensures res0 == two(1)\nfunc F(two func(int) int) int { return 2 }\n", "two is also a variable of this function"},
	"two locals of two types":            {"type A int\n\nfunc F(n int) {\n\tif n > 0 {\n\t\tv := 7\n\t\t_ = v\n\t}\n\tv := A(3)\n\t// @ assert v == 7\n\t_ = v\n}\n", "declares v with more than one type"},
	"== on an unknown type":              {"func F(x float64) {\n\t// @ assert mystery(x) == mystery(x)\n}\n", "cannot tell what type"},
	"function value after a block":       {"func box(n int) int { return n }\n\nfunc use(f func(int) int) {}\n\nfunc F(c int) {\n\tif c > 0 {\n\t\tbox := c\n\t\t_ = box\n\t}\n\tuse(box)\n}\n", "use(tmp0)"},
	"unknown constant after a block":     {"import \"nowhere\"\n\nconst big = nowhere.Max\n\nfunc F(n int) int {\n\tif big := n; big > 0 {\n\t\t_ = big\n\t}\n\treturn big + n\n}\n", "big is the package's here"},

	"constant after a block":      {"const k = 58\n\nfunc F(n int) int {\n\tif n > 0 {\n\t\tk := n\n\t\t_ = k\n\t}\n\treturn k\n}\n", "res0 := 58"},
	"constant hidden twice":       {"const k = 58\n\nfunc F(n int) int {\n\tfor k := n; k < 2; k++ {\n\t}\n\tif n == k {\n\t\treturn 1\n\t}\n\treturn 0\n}\n", "(n == 58)"},
	"package rule and parameter":  {"// @ invariant count >= 0\nvar count int\n\nfunc Set(n int) { count = 1 }\n\n// @ ensures result >= 0\nfunc F(count int) int { return count }\n", "requires globals().glob_count >= 0"},
	"rule on a hiding float":      {"func F(x int, y float64) {\n\tif x > 0 {\n\t\tx := y\n\t\t// @ assert x == x\n\t\t_ = x\n\t}\n}\n", "assert fEq(x_s, x_s)"},
	"rule on a captured float":    {"func F(x float64) func() float64 {\n\treturn func() float64 {\n\t\t// @ assert x == x\n\t\treturn x\n\t}\n}\n", "assert fEq(fval.lit1_env_x, fval.lit1_env_x)"},
	"rule on a boxed float":       {"// @ ensures any(x) == any(x)\nfunc F(x float64) {}\n", "fEq(unboxFlt(boxFlt(x)), unboxFlt(boxFlt(x)))"},
	"rule on a boxed int":         {"// @ ensures any(x) == any(x)\nfunc F(x int) {}\n", "ensures boxInt(x) == boxInt(x)"},
	"local slice hides an array":  {"var latest [3]int\n\nfunc Set(i int) { latest[0] = i }\n\nfunc F(n int) {\n\tlatest := make([]int, 3)\n\t// @ invariant 0 <= i && i <= 3 && (i > 0 ==> latest[0] == 1)\n\tfor i := 0; i < 3; i++ {\n\t\tlatest[0] = 1\n\t}\n}\n", "latest_s.slice_arr"},
	"contracted callback renamed": {"/*@\ncontract C(n int) int\n  ensures result > n\n@*/\n\nfunc inc(n int) int { return n + 1 }\n\n// @ requires inc is C\n// @ ensures res0 > 1\nfunc F(inc func(int) int) int { return inc(1) }\n", "requires ClosureEnv(inc_l)"},
	"addressed local renamed":     {"func box() {}\n\ntype R interface{ Run() }\n\nvar kept map[string]int\n\nfunc F(r R) int {\n\tbox := map[string]int{\"a\": 0}\n\tkept = box\n\tr.Run()\n\treturn box[\"a\"]\n}\n", "exhale acc(box_l.map_Str_Int"},
}

func TestRuleNameMeansItsDeclaration(t *testing.T) {
	for name, c := range ruleNameCases {
		vpr, errs := translateSrc(t, "package p\n\n"+c.src)
		got := vpr
		if len(errs) > 0 {
			got = strings.Join(errs, "\n")
		}
		if !strings.Contains(got, c.want) {
			t.Errorf("%s: want %q in:\n%s", name, c.want, got)
		}
	}
}

// A library function that stores its argument in a package variable is seen to,
// also when another of its blocks has a local of that name.
func TestStoreBesideBlockLocalIsSeen(t *testing.T) {
	const src = "// PKGPATH: gno.land/p/demo/lib\npackage lib\n\nvar saved *int\n\nfunc Keep(b *int, n int) {\n\tif n > 0 {\n\t\tsaved := 1\n\t\t_ = saved\n\t}\n\tkept := b\n\tSTORE\n}\n"
	for store, want := range map[string]bool{"saved = kept": true, "kept = b": false} {
		_, tr := runTempRealms(t, map[string]string{
			"lib.gno":  strings.Replace(src, "STORE", store, 1),
			"call.gno": "// PKGPATH: gno.land/r/demo/call\npackage call\n\nimport \"gno.land/p/demo/lib\"\n\nfunc Do(cur realm) { lib.Keep(new(int), 1) }\n",
		}, "call.gno")
		if got := strings.Contains(strings.Join(tr.errs, "\n"), "writes the frozen state"); got != want {
			t.Errorf("%s: writes = %v, want %v: %q", store, got, want, tr.errs)
		}
	}
}

// A file checked on its own: a local named like a sibling file's variable is
// still a local (FP-54).
func TestLocalNamedLikeSiblingGlobal(t *testing.T) {
	realmFiles, realmFileSet = map[string]string{}, map[string]bool{}
	vpr, _, err := translatePackage([]string{"fp/local_named_sibling_global/witness.gno"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(vpr, "total_s := 5") || strings.Contains(vpr, "glob_total := ") {
		t.Errorf("the local is not kept apart from the package's total:\n%s", vpr)
	}
}

// The parser gives a var's names no position; a leak through one named like a
// type was missed (FP-55), and so was a capture beside a nested parameter.
func TestVarNamesHaveTheirPosition(t *testing.T) {
	realmFiles, realmFileSet = map[string]string{}, map[string]bool{}
	_, tr, err := translatePackage([]string{"fp/leak_through_var_named_type/witness.gno"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(tr.refusals(), "\n"); !strings.Contains(got, "left the realm by returned by Ledger") {
		t.Errorf("the leak through `var held` is not refused:\n%s", got)
	}
	vpr, errs := translateSrc(t, "package p\n\nfunc F() int {\n\tn := 0\n\tf := func() {\n\t\tg := func(n int) int { return n }\n\t\tg(1)\n\t\tn = 7\n\t}\n\tf()\n\treturn n\n}\n")
	if len(errs) > 0 || !strings.Contains(vpr, "lit1_env_n") {
		t.Errorf("the closure does not capture n: %v\n%s", errs, vpr)
	}
}

// Every form of var: a name placeVarNames misses reopens FP-55 without a word.
func TestEveryVarNameIsPlaced(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.gno")
	src := "package p\n\nvar a, b = 1, 2\n\nvar (\n\tc int\n\td, e string\n)\n\nfunc F() int {\n\tvar x int\n\tvar y, z = 1, 2\n\tvar (\n\t\tq int\n\t\tr, _ = 3, 4\n\t)\n" +
		"\tfor i := 0; i < 2; i++ {\n\t\tvar w = i; _ = w\n\t}\n\tf := func() int { var u int; return u }\n\tif x > 0 {\n\t\tvar s int\n\t\treturn s\n\t}\n\treturn x + y + z + q + r + f()\n}\n"
	_, ti, errs := translateAs(t, path, src)
	if ti == nil || !ti.ok {
		t.Fatal(errs)
	}
	fn, err := (*gnolang.Machine)(nil).ParseFile("a.gno", src)
	if err != nil {
		t.Fatal(err)
	}
	placeVarNames(fn, ti)
	placed := 0
	gnolang.Transcribe(fn, func(_ []gnolang.Node, _ gnolang.TransField, _ int, n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
		if vd, ok := n.(*gnolang.ValueDecl); ok && stage == gnolang.TRANS_ENTER {
			for i := range vd.NameExprs {
				if vd.NameExprs[i].GetSpan().Pos.Line == 0 {
					t.Errorf("line %d: %s has no position", vd.GetSpan().Pos.Line, vd.NameExprs[i].Name)
				}
				placed++
			}
		}
		return n, gnolang.TRANS_CONTINUE
	})
	if placed != 14 {
		t.Errorf("%d var names seen, want 14", placed)
	}
}
