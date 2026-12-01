package main

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// initMethod is the emitted init, contract and body.
func initMethod(vpr string) string {
	return regexp.MustCompile(`(?ms)^method init\(.*?^}`).FindString(vpr)
}

// The base case: the initializers run at init's head, init's exit owes the
// invariant, and a package with no init gets one (testdata/init*.gno).
func TestGenesisInit(t *testing.T) {
	for _, c := range []struct {
		file string
		want []string
	}{
		{"testdata/initinv.gno", []string{"ensures globals().glob_x >= 1", "globals().glob_x := 5\n  globals().glob_x := 0"}},
		{"testdata/initinv_ok.gno", []string{"ensures globals().glob_x >= 1", "globals().glob_x := 5\n  globals().glob_x := 1"}},
		{"testdata/initvar.gno", []string{"method init()\n", "ensures globals().glob_x >= 1", "globals().glob_x := 0\n}"}},
		{"testdata/initabstract.gno", []string{"ensures acc(Bank()) && globals().glob_n >= 0", "globals().glob_n := 0\n", "assert perm(Bank()) + write <= write\n  inhale acc(Bank())\n}"}},
		{"testdata/initvacuous.gno", []string{"assert perm(globals().glob_x.T_n) + write <= write\n  inhale P(globals().glob_x)\n}"}},
		{"testdata/initinline.gno", []string{"ensures globals().glob_proposals != null", "tmp7.slice_len := 0", "globals().glob_allowed := tmp7", "tmp9.Proposals_seq := 0\n  globals().glob_proposals := tmp9\n}"}},
	} {
		vpr, tr, err := translatePackage([]string{c.file}, false)
		if err != nil {
			t.Fatal(err)
		}
		if r := tr.refusals(); len(r) > 0 {
			t.Fatalf("%s refused: %v", c.file, r)
		}
		init := initMethod(vpr)
		for _, w := range c.want {
			if !strings.Contains(init, w) {
				t.Errorf("%s: init lacks %q:\n%s", c.file, w, init)
			}
		}
	}
}

// A predicate conjunct init does not fold is a genesis premise; one it folds
// is owed. initabstract owns(Bank()) stays genesis; the inline fold below is
// owed. wugnot's init folded Tok until T211, when the generic reach walk began
// refusing its grc20reg.Register call (sound; the predicate-opacity gap is R-filed).
func TestGenesisPremise(t *testing.T) {
	_, tr, err := translatePackage([]string{"testdata/initabstract.gno"}, false)
	if err != nil {
		t.Fatal(err)
	}
	want := "initabstract: invariant conjunct owns(Bank()) assumed at genesis (nothing establishes it)"
	if untested, _ := splitPremises(tr.premises, tr.oracleChecked); !slices.Contains(untested, want) {
		t.Errorf("want %q among the untested premises, got %q", want, untested)
	}
	// T211: wugnot's init refuses — grc20reg.Register(cross(cur), Token, "") is
	// contract-less, and the walk reaches through *grc20.Token into
	// ledger.balances avl.Tree, whose any values the model cannot bound. Sound
	// (a refusal, not a frame); the predicate-opacity gap that would stop the
	// walk at *PrivateLedger (behind opaque predicate Ledger) is R-filed.
	_, tr, err = translatePackage([]string{"corpus/gno.land/r/gnoland/wugnot/excerpt/wugnot_ledger.gno"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(tr.refusals()) == 0 {
		t.Errorf("wugnot init: want a refusal, got none")
	}
	src := `// @ invariant P(x)
package p

var x *T

type T struct{ n int }

/*@
predicate P(t *T) { acc(t.n) }
@*/

func init() {
	x = &T{}
	// @ fold P(x)
}

func Get() int {
	// @ unfold P(x)
	// @ after fold P(x)
	return x.n
}
`
	vpr, refused := translateSrc(t, src)
	if len(refused) > 0 || strings.Contains(initMethod(vpr), "inhale P(") || !strings.Contains(initMethod(vpr), "ensures P(") {
		t.Errorf("a folded conjunct must be owed, not inhaled (refused %v):\n%s", refused, initMethod(vpr))
	}
}

// What is not modelled starts unknown: two inits, or an initializer calling
// package code, give init no initial value.
func TestGenesisUnknownStart(t *testing.T) {
	for _, src := range []string{
		"// @ invariant x >= 1\npackage p\n\nvar x = 5\n\nfunc init() {}\n\nfunc init() {}\n\nfunc Get() int { return x }\n",
		"// @ invariant x >= 1\npackage p\n\nvar x = 5\nvar y = f()\n\nfunc f() int { x = 0; return 1 }\n\nfunc Get() int { return x }\n",
	} {
		vpr, refused := translateSrc(t, src)
		if len(refused) > 0 {
			t.Fatalf("refused: %v", refused)
		}
		if strings.Contains(vpr, "globals().glob_x := 5") || !strings.Contains(vpr, "ensures globals().glob_x >= 1") {
			t.Errorf("want init owing x >= 1 with no initial value:\n%s", vpr)
		}
	}
}

// An objects tree declared zero or avl.NewTree() starts empty: one inhale at
// init's head, no assignment, and a premise oracle/avl_objects tests.
func TestGenesisTreeStartsEmpty(t *testing.T) {
	vpr, tr, err := translatePackage([]string{"corpus/gno.land/r/nt/grc20reg/v0/grc20reg.gno"}, false)
	if err != nil {
		t.Fatal(err)
	}
	init := initMethod(vpr)
	if !strings.Contains(init, "inhale (forall k: Seq[Int] :: {has(globals().glob_registry, k)} !has(globals().glob_registry, k)) && size(globals().glob_registry) == 0") ||
		strings.Contains(init, "glob_registry :=") {
		t.Errorf("init:\n%s", init)
	}
	p := "grc20reg: registry starts empty (a zero or new avl.Tree holds no key)"
	if !slices.Contains(tr.oracleChecked, p) || slices.Contains(tr.premises, p) {
		t.Errorf("%q not on the tested side: %q", p, tr.oracleChecked)
	}
}

func TestInvConjuncts(t *testing.T) {
	for in, want := range map[string]int{
		"Tok(a, b) && acc(Bank()) && f(a) <= g()": 3,
		"a && b ==> c":                    1,
		"forall k int :: p(k) && q(k)":    1,
		"for each x in m: x > 0 && x < 9": 1,
		`s == "&&" && t`:                  2,
		"(a || b) && c":                   2,
	} {
		if got := len(invConjuncts(in)); got != want {
			t.Errorf("invConjuncts(%q) = %d parts, want %d", in, got, want)
		}
	}
}

// Out of T97's scope, pinned here: a type invariant's constructor already
// owes it, as every exported entry returning a *T does (testdata/typeinv.gno).
func TestTypeInvariantConstructorOwesIt(t *testing.T) {
	vpr, _, err := translatePackage([]string{"testdata/typeinv.gno"}, false)
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?ms)^method NewCounter\(.*?^\{`).FindString(vpr)
	if !strings.Contains(m, "ensures (res0 != null ==> (res0.Counter_n >= 0 && res0.Counter_n <= res0.Counter_max))") {
		t.Errorf("NewCounter does not owe Counter's invariant:\n%s", m)
	}
}

// TestImplications pins the ==> / <==> desugaring (T186): <==> is the loosest
// binder and splits first so the ==> inside <==> is never misread as the iff.
func TestImplications(t *testing.T) {
	for in, want := range map[string]string{
		"a ==> b":        "implies(a, b)",
		"a <==> b":       "implies(a, b) && implies(b, a)",
		"a && b ==> c":   "implies(a && b, c)",
		"a ==> b ==> c":  "implies(a, implies(b, c))",
		"a <==> b ==> c": "implies(a, implies(b, c)) && implies(implies(b, c), a)",
	} {
		if got := implications(in); got != want {
			t.Errorf("implications(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestResugar(t *testing.T) {
	for in, want := range map[string]string{
		"acc(Bank())":      "owns(Bank())",
		"acc(x.f, 1/2)":    "reads(x.f)",
		"acc(x.f, 1/4)":    "acc(x.f, 1/4)",
		"Tok(Token, adm)":  "Tok(Token, adm)",
		"acc(a) && acc(b)": "acc(a) && acc(b)",
	} {
		if got := resugar(in); got != want {
			t.Errorf("resugar(%q) = %q, want %q", in, got, want)
		}
	}
}

// The genesis head needs every initializer side-effect-free; one that is
// not leaves the start unknown (no head), and init still owes the invariant.
func TestGenesisEffectFreeRule(t *testing.T) {
	head := "// @ invariant x >= 1\npackage p\n\nimport (\n\t\"errors\"\n\t\"sort\"\n\t\"strings\"\n)\n\nvar _ = errors.New\nvar _ = strings.Index\nvar _ = sort.IsSorted\n\ntype byX []int\n\nfunc (b byX) Len() int { return 0 }\nfunc (b byX) Less(i, j int) bool { return false }\nfunc (b byX) Swap(i, j int) {}\n\nvar x = 5\n\nfunc Get() int { return x }\n\nfunc f() int { return 1 }\n\nvar g = f\n\nvar s = []int{1, 2}\n\ntype T struct{ n int }\n\nvar m = map[string]int{}\n\n"
	for init, accept := range map[string]bool{
		"var a = 3 + len(\"ab\")":                                              true,
		"var a = []int{1, len(s)}":                                             true,
		"var a = &T{n: 1}":                                                     true,
		"var a = errors.New(\"e\")":                                            true,
		"var a = strings.Index(\"ab\", \"b\")":                                 true,
		"var a = int64(x)":                                                     true,
		"var a = func() int { return x }":                                      true,
		"var a = copy(s, []int{0})":                                            false,
		"var a = append(s, 3)":                                                 false,
		"var a = f()":                                                          true,
		"var a = k(2)\n\nfunc k(n int) int { return n + 1 }":                   true,
		"var a = k()\n\nfunc k() int { y := 1; return y }":                     false,
		"var a = k()\n\nfunc k() int { return Get() }":                         false,
		"var a = k(f)\n\nfunc k(h func() int) int { return 1 }":                false,
		"var a = k(1)\n\nfunc k(n int) int { return k(n) }":                    false,
		"var a = func() int { return 1 }()":                                    false,
		"var a = strings.Index(string(rune(x)), \"b\")":                        false,
		"var a = errors.New(strings.Repeat(\"a\", x))":                         false,
		"var a = strings.IndexFunc(\"a\", func(r rune) bool { return false })": false,
		"var a = T{}.n":                                                        true,
		"var a = strings.Index(string(rune(3)), \"b\")":                        true,
		"var a = sort.IsSorted(byX{})":                                         false,
		"var a = strings.NewReplacer(\"a\", \"b\").Replace(\"a\")":             false,
		"func init() { x = x + 1 }\nvar a = 1":                                 true,
	} {
		vpr, _ := translateSrc(t, head+init+"\n")
		got := strings.Contains(initMethod(vpr), "globals().glob_x := 5")
		if got != accept {
			t.Errorf("%q: head built %v, want %v", init, got, accept)
		}
	}
	// A global func value handed to an initializer call is refused like the direct form.
	_, refused := translateSrc(t, head+"var a = strings.IndexFunc(\"a\", h)\n\nvar h = func(r rune) bool { return false }\n")
	if !slices.ContainsFunc(refused, func(r string) bool { return strings.Contains(r, "passing the function value in h") }) {
		t.Errorf("want the global func value refused, got %v", refused)
	}
}

// An inlineable function of another file passes effectFree with that file's
// types, but is never inlined into the head: a global it builds and the
// invariant names starts unknown.
func TestGenesisInlineOtherFile(t *testing.T) {
	for inv, accept := range map[string]bool{"x >= 1": true, "x >= 1 && y >= 1": false} {
		dir := t.TempDir()
		a := filepath.Join(dir, "a.gno")
		b := filepath.Join(dir, "b.gno")
		os.WriteFile(a, []byte("// @ invariant "+inv+"\npackage p\n\nvar x = 5\n\nvar y = k()\n\nfunc Get() int { return x + y }\n"), 0o644)
		os.WriteFile(b, []byte("package p\n\nfunc k() int {\n\treturn 1\n}\n"), 0o644)
		vpr, _, err := translatePackage([]string{a, b}, false)
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(initMethod(vpr), "globals().glob_x := 5"); got != accept {
			t.Errorf("invariant %q: head built %v, want %v", inv, got, accept)
		}
	}
}
