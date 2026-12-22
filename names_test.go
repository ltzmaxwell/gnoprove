package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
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

// stricterCases cost an extra refusal under the reused name. That is safe, so
// only that nothing else is lost is checked.
var stricterCases = map[string]bool{
	"parameter_over_function":                      true,
	"parameter_over_pure_function":                 true,
	"crossing_parameter_over_function":             true,
	"global_write_through_parameter_over_function": true,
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
			if stricterCases[c.name] {
				for _, r := range strings.Split(back(wantR), "\n") {
					if !strings.Contains(gotR, r) {
						t.Errorf("a refusal is lost: %s", r)
					}
				}
				if gotR == back(wantR) {
					t.Error("no extra refusal any more: drop it from stricterCases")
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
