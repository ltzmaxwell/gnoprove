package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEveryFieldIsDeclared(t *testing.T) {
	for _, p := range goldens(t) {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if got := undeclaredFields(string(b)); len(got) > 0 {
			t.Errorf("%s reads what it never declares: %v", p, got)
		}
	}
}

func TestEveryCallIsDeclared(t *testing.T) {
	for _, p := range goldens(t) {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if got := undeclaredCalls(string(b)); len(got) > 0 {
			t.Errorf("%s calls what it never declares: %v", p, got)
		}
	}
}

func TestEveryCallHasTheRightArity(t *testing.T) {
	for _, p := range goldens(t) {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if got := arityMismatches(string(b)); len(got) > 0 {
			t.Errorf("%s calls with the wrong number of arguments: %v", p, got)
		}
	}
}

// goldens lists every committed .vpr file.
func goldens(t *testing.T) []string {
	t.Helper()
	paths, err := filepath.Glob("testdata/*.vpr")
	if err != nil {
		t.Fatal(err)
	}
	filepath.Walk("corpus", func(p string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() && strings.HasSuffix(p, ".vpr") {
			paths = append(paths, p)
		}
		return nil
	})
	return paths
}

// The vacuity probes are derived files: a probe generator that emits Viper
// the backend cannot read turns a real answer into INCONCLUSIVE, and until
// now that only showed up in a Docker run. The same structural checks cost
// milliseconds here.
func TestEveryCallBindsTheRightResults(t *testing.T) {
	for _, p := range goldens(t) {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if got := resultArity(string(b)); len(got) > 0 {
			t.Errorf("%s binds the wrong number of results: %v", p, got)
		}
	}
}

func TestProbesAreWellFormed(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping fixture sweep in -short mode")
	}
	for _, gno := range gnoFiles(t) {
		t.Run(short(gno), func(t *testing.T) {
			vpr, tr, err := cachedTranslate("", gno)
			if err != nil {
				t.Fatalf("translate: %v", err)
			}
			for _, p := range []struct {
				name string
				text string
			}{
				{"vacuity", mustProbe(vacuityProbeWithFacts(vpr, tr.pureEmitted(), tr.vacTypeFacts()))},
				{"body", mustProbe(bodyProbe(vpr))},
			} {
				// Empty would make this test pass by proving nothing,
				// which is the fault the probes themselves look for.
				if strings.TrimSpace(p.text) == "" {
					t.Errorf("%s probe is empty", p.name)
					continue
				}
				for _, fault := range selfCheck(p.text) {
					t.Errorf("%s probe: %s", p.name, fault)
				}
			}
		})
	}
}

func mustProbe(text string, _ []probe) string { return text }

// TestUndeclaredResult pins the fourth structural check. A `// @ pure`
// function kept the `res0` every other contract uses, Viper calls a
// function's result `result`, and the file was thrown away whole.
func TestUndeclaredResult(t *testing.T) {
	cases := []struct {
		name string
		vpr  string
		want bool
	}{
		{"function naming res0", "function f(a: Int): Int\n  ensures res0 == a\n{ a }\n", true},
		{"function naming result", "function f(a: Int): Int\n  ensures result == a\n{ a }\n", false},
		{"method naming its own", "method m(a: Int) returns (res0: Int)\n  ensures res0 == a\n{\n}\n", false},
		{"method naming another's", "method m(a: Int) returns (res0: Int)\n  ensures res1 == a\n{\n}\n", true},
		{"method with no results", "method m(a: Int)\n  requires a > 0\n{\n}\n", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := len(undeclaredResults(c.vpr)) > 0; got != c.want {
				t.Errorf("undeclaredResults = %v, want %v\n%s", undeclaredResults(c.vpr), c.want, c.vpr)
			}
		})
	}
}

// TestDuplicateIdentifier pins the fifth structural check. Viper has
// one namespace per file, so a ghost `pure func callerOf` collides
// both with a package function of that name and with a body's own
// local, and either duplicate costs every proof in the file.
func TestDuplicateIdentifier(t *testing.T) {
	cases := []struct {
		name string
		vpr  string
		want int
	}{
		{"a local and a declaration",
			"function caller(r: Ref): Int\n{ 1 }\n\nmethod m()\n{\n  var caller: Int\n}\n", 1},
		{"two declarations",
			"function callerOf(r: Ref): Int\n{ 1 }\n\nmethod callerOf(r: Ref)\n{\n}\n", 1},
		{"a local that clashes with nothing",
			"function other(r: Ref): Int\n{ 1 }\n\nmethod m()\n{\n  var caller: Int\n}\n", 0},
		{"one name in two bodies",
			"method a()\n{\n  var x: Int\n}\n\nmethod b()\n{\n  var x: Int\n}\n", 0},
		{"a parameter and a declaration",
			"function gnoRem(a: Int, b: Int): Int\n{ a }\n\nfunction b(): Ref\n", 1},
		{"a parameter that clashes with nothing",
			"function gnoRem(a: Int, b: Int): Int\n{ a }\n\nfunction c(): Ref\n", 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := duplicateIdentifiers(c.vpr); len(got) != c.want {
				t.Errorf("duplicateIdentifiers = %v, want %d", got, c.want)
			}
		})
	}
}

// TestNonLocalBinding pins the seventh structural check. Viper binds a
// call's results to local variables only, and a field target sat in
// avl -- this project's own flagship example -- and in pager, costing
// each the whole file. A comma inside aloc(a, i) is not a separator.
func TestNonLocalBinding(t *testing.T) {
	cases := []struct {
		name string
		vpr  string
		want int
	}{
		{"a field target",
			"method m()\n{\n  n.Node_left, ok := Set(x)\n}\n", 1},
		{"local targets",
			"method m()\n{\n  a, ok := Set(x)\n}\n", 0},
		{"one target that is a field",
			"method m()\n{\n  n.Node_left := Set(x)\n}\n", 0},
		{"a comma inside an index is not a separator",
			"method m()\n{\n  aloc(s.slice_arr, i).elem_Int := f(x)\n}\n", 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := nonLocalBindings(c.vpr); len(got) != c.want {
				t.Errorf("nonLocalBindings = %v, want %d", got, c.want)
			}
		})
	}
}

// TestStrayTemporary pins the sixth structural check. Per-call state
// draining into the wrong body put `unfold ClosureEnv(tmp15)` inside a
// lifted literal that never declared it, and the backend threw away
// p/jeronimoalbi/expect/v0/func.gno for it. A temporary has a shape no
// author writes, so an undeclared one is always ours.
func TestStrayTemporary(t *testing.T) {
	cases := []struct {
		name string
		vpr  string
		want int
	}{
		{"a temporary from another body",
			"method a()\n{\n  var tmp1: Ref\n}\n\nmethod b()\n{\n  unfold ClosureEnv(tmp1)\n}\n", 1},
		{"its own temporary",
			"method b()\n{\n  var tmp1: Ref\n  unfold ClosureEnv(tmp1)\n}\n", 0},
		{"named once however often it is used",
			"method b()\n{\n  tmp1 := 1\n  tmp1 := tmp1 + 1\n}\n", 1},
		{"a user name that merely starts with tmp",
			"method b()\n{\n  var tmpfile: Ref\n  unfold ClosureEnv(tmpfile)\n}\n", 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := strayTemporaries(c.vpr); len(got) != c.want {
				t.Errorf("strayTemporaries = %v, want %d", got, c.want)
			}
		})
	}
}

// TestHeapMovedStructKeepsItsLocation pins a fault that cost whole
// files. `var x Buf` is a struct value, so writing one element of its
// array means rebuilding the value -- but `&x` moves it to the heap,
// where the field has a location. Rebuilding that one emitted
// `x := Box_v_mk(...)` for an x declared a Ref, which the backend
// rejects, and with it every other proof in the file.
func TestHeapMovedStructKeepsItsLocation(t *testing.T) {
	vpr, _, err := translatePackage([]string{"testdata/heapmoved.gno"}, false)
	if err != nil {
		t.Fatal(err)
	}
	body := vpr[strings.Index(vpr, "method cloneInto"):]
	body = body[:strings.Index(body, "\n}")]
	if !strings.Contains(body, "x_c.Box_arr := x_c.Box_arr[0 := 7]") {
		t.Errorf("the element write did not go to the heap field:\n%s", body)
	}
	if strings.Contains(body, "Box_v_mk") {
		t.Errorf("a heap-moved local was rebuilt as a value:\n%s", body)
	}
}

// TestUnnamedParam pins the eighth structural check: a lifted
// `func(address) bool` emitted `lit4(f: Ref, : Ref)`, which Viper cannot parse.
func TestUnnamedParam(t *testing.T) {
	cases := []struct {
		name string
		vpr  string
		want int
	}{
		{"a parameter with no name",
			"method lit4(f: Ref, : Seq[Int]) returns (res0: Bool)\n{\n}\n", 1},
		{"the first parameter has no name",
			"function f(: Int): Int\n", 1},
		{"every parameter named, one a map",
			"method m(f: Ref, m: Map[Int, Ref], s: Seq[Int])\n", 0},
		{"no parameters",
			"function globals(): Ref\n", 0},
		{"a comment is not a declaration",
			"// method lit4(f: Ref, : Ref)\nmethod ok(a: Int)\n", 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := unnamedParams(c.vpr); len(got) != c.want {
				t.Errorf("unnamedParams = %v, want %d", got, c.want)
			}
		})
	}
}

// TestUnnamedParamWired asserts selfCheck, the entry point behind every
// INTERNAL line, reports the eighth check and not only its helper.
func TestUnnamedParamWired(t *testing.T) {
	for _, f := range selfCheck("method m(: Int)\n{\n}\n") {
		if strings.Contains(f, "parameter with no name") {
			return
		}
	}
	t.Errorf("selfCheck does not report a parameter with no name")
}

// TestSelfCheckUndeclaredLocal pins the scope check: a cell written in a
// body that never declares it (p/nt/bptree, p/onbloc/json) is reported,
// and the same body with the cell declared, or the pointer a parameter, is not.
func TestSelfCheckUndeclaredLocal(t *testing.T) {
	cases := []struct {
		vpr  string
		want int
	}{
		{"method m() returns (res0: Int)\n{\n  var tmp1: Ref\n  stack_c.ptr_Ref := tmp1\n  res0 := 0\n}\n", 1},
		{"method m() returns (res0: Int)\n{\n  var stack_c: Ref\n  stack_c := new(ptr_Ref)\n  res0 := stack_c.ptr_Ref.slice_len\n}\n", 0},
		{"method m(stack: Ref)\n  requires acc(stack.ptr_Ref)\n{\n  stack.ptr_Ref := null\n}\n", 0},
		{"function f(a: Ref): Int\n  requires forall x: Ref :: x == a ==> acc(x.f)\n{ let y == (a) in y.f }\n", 0},
	}
	for _, c := range cases {
		if got := undeclaredLocals(c.vpr); len(got) != c.want {
			t.Errorf("undeclaredLocals = %v, want %d for\n%s", got, c.want, c.vpr)
		}
	}
	for _, f := range selfCheck(cases[0].vpr) {
		if strings.Contains(f, "m uses stack_c") {
			return
		}
	}
	t.Errorf("selfCheck does not report an undeclared local")
}

// TestSelfCheckContractName pins the contract half of the scope check: a
// name an ensures reads that nothing declares (`result_g` in a method) is
// reported; fields, calls, binders, results and globals are not.
func TestSelfCheckContractName(t *testing.T) {
	bad := "method inc(a: Int) returns (res0: Int)\n  ensures result_g == a + 1\n{\n  res0 := a + 1\n}\n"
	if got := undeclaredLocals(bad); len(got) != 1 || got[0] != "inc uses result_g" {
		t.Errorf("undeclaredLocals = %v, want [inc uses result_g]", got)
	}
	found := false
	for _, f := range selfCheck(bad) {
		found = found || strings.Contains(f, "inc uses result_g")
	}
	if !found {
		t.Errorf("selfCheck does not report a contract name nothing declares")
	}
	good := "field f: Int\nfunction g(x: Int): Int\n  ensures result == x\n\n" +
		"method m(p: Ref, a: Int) returns (res0: Int)\n  requires acc(p.f, 1/2) && g(a) > 0\n" +
		"  ensures forall i: Int :: i in Seq(1, 2) ==> res0 >= old(p.f) - i\n{\n  var k: Int\n" +
		"  while (k < a)\n    invariant k <= a && 0 <= 10\n  {\n    k := k + 1\n  }\n  res0 := k\n}\n"
	if got := undeclaredLocals(good); len(got) != 0 {
		t.Errorf("undeclaredLocals = %v, want none", got)
	}
}

func TestSelfCheckUntypedDecl(t *testing.T) {
	vpr := "method m(a0: Int)\n{\n  var __l: \n  var ok: Bool\n  __l := a0\n}\n"
	got := untypedDecls(vpr)
	if len(got) != 1 || got[0] != "__l" {
		t.Fatalf("untypedDecls = %v, want [__l]", got)
	}
	if got := untypedDecls("method m(a0: Int)\n{\n  var ok: Bool\n}\n"); len(got) != 0 {
		t.Fatalf("untypedDecls on a typed var = %v", got)
	}
}

// TestMapBackNamesTheFit: a fit has no Gno line, so an error inside one
// says which fit it is.
func TestMapBackNamesTheFit(t *testing.T) {
	vpr := "method g(a: Int)\n{\n}\nmethod fit_C_g(a: Int) returns (res0: Int)\n{\n  res0 := g(a)\n}\n"
	got := mapBack("[1] The precondition of method g might not hold. (x.vpr@6.3--6.14)", "x.gno", vpr, nil)
	if !strings.Contains(got, "x.gno: in fit_C_g: [1] The precondition") {
		t.Errorf("the fit is not named:\n%s", got)
	}
	if got := mapBack("[2] Postcondition of g might not hold. (x.vpr@2.1--2.2)", "x.gno", vpr, nil); strings.Contains(got, "fit_") {
		t.Errorf("an error outside a fit names one:\n%s", got)
	}
}

// TestMapBackNamesTheGnoLine: a common backend error names the enclosing
// Gno declaration by file and line, not just the file.
func TestMapBackNamesTheGnoLine(t *testing.T) {
	vpr := "method f()\n{\n  assert false\n}\n"
	got := mapBack("[0] Postcondition of f might not hold. (x.vpr@3.10--3.20)", "a.gno", vpr, map[string]int{"f": 42})
	if !strings.Contains(got, "a.gno:42:") || !strings.Contains(got, "in f:") {
		t.Errorf("the Gno declaration line is missing: %q", got)
	}
	fit := "method fit_C_g(a: Int)\n{\n  assert false\n}\n"
	if got := mapBack("[1] Assert might fail. (x.vpr@3.3--3.20)", "x.gno", fit, map[string]int{"f": 42}); !strings.HasPrefix(got, "x.gno: in fit_C_g:") {
		t.Errorf("a fit got an invented Gno line: %q", got)
	}
}

// TestMapBackNamesTheBanker: a failed banker assertion names its VM panic,
// the note the filetests scorer reads back.
func TestMapBackNamesTheBanker(t *testing.T) {
	vpr := "method m(a0: Ref, a1: Seq[Int])\n{\n  assert validDenom(a1) // banker: invalid denom\n}\n"
	got := mapBack("[1] Assert might fail. (x.vpr@3.3--3.20)", "x.gno", vpr, nil)
	if !strings.Contains(got, "banker: invalid denom") {
		t.Errorf("banker note missing:\n%s", got)
	}
	if other := mapBack("[1] Assert might fail. (x.vpr@1.1--1.2)", "x.gno", vpr, nil); strings.Contains(other, "banker:") {
		t.Errorf("a non-banker line got a banker note:\n%s", other)
	}
}

// TestPanicFitIsMarked: a fit discharged on a panic path is not totality,
// and the CALLBACKS line says so; a fit without one is left alone.
func TestPanicFitIsMarked(t *testing.T) {
	vpr := "method g(a: Int)\n{\n  assume false // panic\n}\nmethod h(a: Int)\n{\n}\n"
	got := markPanicFits([]string{"fit_C_g checks g against C", "fit_C_h checks h against C", "run.cb is C"}, vpr)
	if !strings.HasSuffix(got[0], ": checked (a panic path proves nothing)") {
		t.Errorf("g's fit is not marked: %q", got[0])
	}
	if got[1] != "fit_C_h checks h against C" || got[2] != "run.cb is C" {
		t.Errorf("a fit with no panic path was marked: %q", got[1:])
	}
}
