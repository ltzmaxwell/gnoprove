package main

import (
	"bytes"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

// TestHoistDecls covers the rule that cost 263 errors in one file before
// it existed: Viper's locals are block-scoped and the blocks here are
// flattened, so a declaration has to reach the top of its method.
func TestHoistDecls(t *testing.T) {
	cases := []struct {
		name, body, want, conflict string
	}{
		{
			name: "lifted out of a branch",
			body: "  if (b) {\n    var i: Int\n    i := 1\n  } else {\n    i := 2\n  }\n",
			want: "  var i: Int\n  if (b) {\n    i := 1\n  } else {\n    i := 2\n  }\n",
		},
		{
			name: "the same name twice keeps one declaration",
			body: "  var x: Int\n  x := 1\n  var x: Int\n  x := 2\n",
			want: "  var x: Int\n  x := 1\n  x := 2\n",
		},
		{
			name:     "two types for one name is a conflict",
			body:     "  var x: Int\n  var x: Bool\n",
			conflict: "both Int and Bool",
		},
		{
			name: "nothing to hoist is left alone",
			body: "  res0 := 1\n",
			want: "  res0 := 1\n",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, conflict := hoistDecls(c.body)
			if c.conflict != "" {
				if !strings.Contains(conflict, c.conflict) {
					t.Fatalf("conflict = %q, want it to mention %q", conflict, c.conflict)
				}
				return
			}
			if conflict != "" {
				t.Fatalf("unexpected conflict: %s", conflict)
			}
			if got != c.want {
				t.Errorf("got:\n%s\nwant:\n%s", got, c.want)
			}
		})
	}
}

// TestDeclaredName is the parser the hoist leans on. It has to say no to
// anything that merely starts with the word.
func TestDeclaredName(t *testing.T) {
	cases := []struct{ line, name, typ string }{
		{"  var i: Int", "i", "Int"},
		{"var s: Seq[Int]", "s", "Seq[Int]"},
		{"  var x: Map[Int, Ref]", "x", "Map[Int, Ref]"},
		{"  variable := 1", "", ""},
		{"  // var i: Int", "", ""},
		{"  res0 := 1", "", ""},
		{"  var a, b: Int", "", ""},
	}
	for _, c := range cases {
		name, typ, ok := declaredName(c.line)
		if c.name == "" {
			if ok {
				t.Errorf("%q: read as a declaration of %q", c.line, name)
			}
			continue
		}
		if !ok || name != c.name || typ != c.typ {
			t.Errorf("%q: got (%q, %q, %v), want (%q, %q, true)", c.line, name, typ, ok, c.name, c.typ)
		}
	}
}

// TestAdtDestructor guards the check that keeps acc() off a part of a
// value. Silicon crashed on that rather than reporting it.
func TestAdtDestructor(t *testing.T) {
	tr := &translator{fields: map[string][]structField{
		"ReadonlySet": {{name: "set"}},
		"Holder":      {{name: "in"}},
		"Inner":       {{name: "n"}},
		"boards_User": {{name: "Roles"}},
	}}
	yes := []string{"r.ReadonlySet_v_set", "h.Holder_v_in.Inner_v_n", "ref.boards_User_v_Roles"}
	no := []string{"r.ReadonlySet_v_set.Set_tree", "o.Outer_in", "s.slice_len", "x"}
	for _, s := range yes {
		if !tr.adtDestructor(s) {
			t.Errorf("%q should be a destructor", s)
		}
	}
	for _, s := range no {
		if tr.adtDestructor(s) {
			t.Errorf("%q should not be a destructor", s)
		}
	}
}

// TestNamePath decides whether a range loop writes to the map it walks.
// A path it cannot render means "assume the worst", so "" is a real answer.
func TestNamePath(t *testing.T) {
	if got := namePath(nameExpr("m")); got != "m" {
		t.Errorf("m: got %q", got)
	}
	if got := namePath(selExpr(nameExpr("r"), "callbacks")); got != "r.callbacks" {
		t.Errorf("r.callbacks: got %q", got)
	}
	if got := namePath(selExpr(selExpr(nameExpr("a"), "b"), "c")); got != "a.b.c" {
		t.Errorf("a.b.c: got %q", got)
	}
}

func TestMangleType(t *testing.T) {
	if got := mangleType("interface{String() string}"); strings.ContainsAny(got, " {}()") {
		t.Errorf("mangled form still has punctuation: %q", got)
	}
	if mangleType("map[string]int") == mangleType("map[string]bool") {
		t.Error("two different maps mangled to one tag")
	}
}

// A backend that exits non-zero without an error line is named as a crash,
// with its exit status and the first thing it wrote to stderr.
func TestBackendFaultNamesExitAndStderr(t *testing.T) {
	got := backendFault(siliconResult{
		text:   "Type checker warning: Function contains specific permission amount\n",
		stderr: "\nException in thread \"main\" java.lang.StackOverflowError\n\tat viper.silicon\n",
		code:   137,
	})
	for _, want := range []string{"status 137", "crashed", `Exception in thread "main" java.lang.StackOverflowError`} {
		if !strings.Contains(got, want) {
			t.Errorf("backendFault = %q, missing %q", got, want)
		}
	}
	if got := backendFault(siliconResult{timedOut: true, code: 137}); !strings.Contains(got, "timed out") {
		t.Errorf("a timeout is reported as %q", got)
	}
}

// TestLongStringIsDeclared: a long string is a function stating each byte,
// declared once; a short one stays an inline sequence.
func TestLongStringIsDeclared(t *testing.T) {
	tr := &translator{helpers: map[string]string{}}
	if got := tr.stringConst(gnolang.Span{}, `"ab"`); got != "Seq(97, 98)" {
		t.Errorf("short string = %q", got)
	}
	long := `"` + strings.Repeat("x", longString) + `y"`
	name := tr.stringConst(gnolang.Span{}, long)
	if tr.stringConst(gnolang.Span{}, long) != name || len(tr.helperOrder) != 1 {
		t.Fatalf("declared %d times as %q", len(tr.helperOrder), name)
	}
	decl := tr.strDecl(strings.TrimSuffix(name, "()"))
	for _, want := range []string{fmt.Sprintf("|result| == %d", longString+1), "result[0] == 120", fmt.Sprintf("result[%d] == 121", longString)} {
		if !strings.Contains(decl, want) {
			t.Errorf("declaration %q lacks %q", decl, want)
		}
	}
}

// TestOpaqueLongString: over opaqueString bytes a constant states only its
// length, unless a contract names it.
func TestOpaqueLongString(t *testing.T) {
	tr := &translator{helpers: map[string]string{}}
	long := `"` + strings.Repeat("x", opaqueString) + `y"`
	name := strings.TrimSuffix(tr.stringConst(gnolang.Span{}, long), "()")
	if d := tr.strDecl(name); !strings.Contains(d, "|result| == 257") || strings.Contains(d, "result[0]") {
		t.Errorf("opaque declaration = %q", d)
	}
	tr.nameString(long)
	if d := tr.strDecl(name); !strings.Contains(d, "result[256] == 121") {
		t.Errorf("named declaration lacks its bytes: %q", d)
	}
	edge := `"` + strings.Repeat("x", opaqueString) + `"`
	if d := tr.strDecl(strings.TrimSuffix(tr.stringConst(gnolang.Span{}, edge), "()")); !strings.Contains(d, "result[255] == 120") {
		t.Errorf("a %d-byte constant lost its bytes: %q", opaqueString, d)
	}
}

// TestProverCrashIsRefused: a Silicon exception is named as a refusal with
// its line, not as a timeout, even when the run was killed afterwards.
func TestProverCrashIsRefused(t *testing.T) {
	text := "Silicon 1.1-SNAPSHOT\n15:00:20.152 [w-8] ERROR viper - An exception was thrown while verifying method `F`.\n"
	got := backendFault(siliconResult{text: text, code: 137})
	for _, want := range []string{"refused", "An exception was thrown while verifying method `F`."} {
		if !strings.Contains(got, want) {
			t.Errorf("backendFault = %q, missing %q", got, want)
		}
	}
	if strings.Contains(got, "no verdict") || strings.Contains(got, "timed out") {
		t.Errorf("a crash is reported as %q", got)
	}
	// With -z3 the crash is that Z3's, not the image's.
	got = backendFault(siliconResult{text: text, code: 137, z3: "/opt/z3/bin"})
	if strings.Contains(got, "4.16") || !strings.Contains(got, "/opt/z3/bin") {
		t.Errorf("a -z3 crash is reported as %q", got)
	}
	var mu sync.Mutex
	var buf bytes.Buffer
	w := throwWatch{&mu, &buf, make(chan struct{}), &sync.Once{}}
	cut := strings.Index(text, "exception") + 3
	w.Write([]byte(text[:cut]))
	w.Write([]byte(text[cut:]))
	select {
	case <-w.threw:
	default:
		t.Error("a throw split across writes was not noticed")
	}
}

// TestLongStringCollisionRefuses: a hash hit with other text is an error,
// never the first string's bytes standing in for the second's.
func TestLongStringCollisionRefuses(t *testing.T) {
	tr := &translator{helpers: map[string]string{}}
	long := `"` + strings.Repeat("z", longString+1) + `"`
	name := strings.TrimSuffix(tr.stringConst(gnolang.Span{}, long), "()")
	tr.strText[name] = "some other string"
	tr.stringConst(gnolang.Span{}, long)
	if len(tr.errs) != 1 || !strings.Contains(tr.errs[0], "hash to "+name) {
		t.Fatalf("collision not refused: %q", tr.errs)
	}
}

// TestStringConcatInContract: + on strings is ++ at every level of a chain,
// whichever way it nests and wherever the literal sits.
func TestStringConcatInContract(t *testing.T) {
	vpr, tr := translateIn(t, map[string]string{
		"a.gno": "package demo\n\n" +
			"// @ ensures res0 == a + b + c + a\n" +
			"// @ ensures res0 == a + (b + c) + a\n" +
			"// @ ensures len(\"x\" + a + b) == 1 + len(a) + len(b)\n" +
			"func J(a string, b string, c string) string {\n\treturn a + b + c + a\n}\n",
	}, "a.gno")
	if got := tr.refusals(); len(got) > 0 {
		t.Fatalf("refused: %v", got)
	}
	for _, want := range []string{
		"ensures res0 == (((a ++ b) ++ c) ++ a)",
		"ensures res0 == ((a ++ ((b ++ c))) ++ a)",
		"ensures |((Seq(120) ++ a) ++ b)| == 1 + |a| + |b|",
	} {
		if !strings.Contains(vpr, want) {
			t.Errorf("output lacks %q:\n%s", want, vpr)
		}
	}
}

// TestClassifyTimeout: a run the limit stopped is "backend failed" with the
// limit as its reason, even when Silicon printed something first.
func TestClassifyTimeout(t *testing.T) {
	text := "Type checker warning: x found\n\nInteraction with prover timed out after 10m0s\n"
	v, why := classify(text)
	if v != "backend failed" || len(why) != 1 || why[0] != "timed out after 10m0s" {
		t.Errorf("classify = %q %q", v, why)
	}
}

// Sized arithmetic wraps as the VM does; widening and constants do not.
func TestSizedArithmeticWraps(t *testing.T) {
	vpr, _ := translateIn(t, map[string]string{
		"a.gno": "package demo\n\n" +
			"func f(a int64, b uint8, c int) (int8, int, uint64, int64, int, int64) {\n" +
			"\treturn int8(a), int(b), uint64(c), -a, 1 << 3, a / a\n}\n",
	}, "a.gno")
	for _, want := range []string{
		"inhale inI64(a)", "inhale inU8(b)",
		"res0 := wrapI8(a)", "res1 := b\n", "res2 := wrapU64(c)",
		"res3 := wrapI64((-a))", "res4 := 8\n", "(a == -1 ? wrapI64(-(a)) : gnoQuo(a, a))",
		"{ inI64(a) ? a : (a + 9223372036854775808) % 18446744073709551616 - 9223372036854775808 }",
	} {
		if !strings.Contains(vpr, want) {
			t.Errorf("output lacks %q", want)
		}
	}
}

// A sized read carries its range where it happens, but not under a guard
// that may make it undefined, and a loop condition's ranges go to the top
// of the body so the loop keeps its shape.
func TestReadRange(t *testing.T) {
	vpr, _ := translateIn(t, map[string]string{
		"a.gno": "package demo\n\n" +
			"type C struct{ n uint8 }\n\n" +
			"func g(p *int, s []int, c C) bool {\n" +
			"\tfor i := 0; i < len(s); i++ {\n\t}\n" +
			"\treturn p != nil && *p > 0 && c.n > 0\n}\n",
	}, "a.gno")
	for _, want := range []string{
		"inhale perm(p.ptr_Int) > none ==> inI64(p.ptr_Int)",
		"inhale inU8(c.C_v_n)",
		"while ((i < s.slice_len))",
		"  {\n    inhale 0 <= s.slice_len && s.slice_len <= 9223372036854775807\n",
	} {
		if !strings.Contains(vpr, want) {
			t.Errorf("output lacks %q", want)
		}
	}
	if strings.Contains(vpr, "inhale inI64(p.ptr_Int)") {
		t.Errorf("a read under p != nil && was given a range before the guard")
	}
}

// TestAnonStructKeys: an anonymous struct is keyed by field names and types,
// as Gno identifies it: a tag does not split the ADT, a field type does.
func TestAnonStructKeys(t *testing.T) {
	src := `package p
var a = []struct{ N string; M int }{{"x", 1}}
var b = []struct{ N string; M int }{{"y", 2}}
var c = []struct{ N string; M bool }{{"z", true}}
var d = []struct{ N string "n"; M int }{{"t", 3}}
// @ ensures result == a[0].N
func F() string { return a[0].N }
// @ ensures result == b[0].N
func G() string { return b[0].N }
// @ ensures result == c[0].N
func H() string { return c[0].N }
// @ ensures result == d[0].N
func I() string { return d[0].N }
`
	got, refused := translateSrc(t, src)
	if len(refused) > 0 {
		t.Fatalf("refused: %v", refused)
	}
	if n := strings.Count(got, "\nadt anon"); n != 2 {
		t.Errorf("%d anonymous ADTs, want 2 (a, b and the tagged d share one):\n%s", n, got)
	}
}
