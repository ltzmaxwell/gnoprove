package main

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

// crossPkg writes a fake gno root holding one dependency package and one
// file that imports it, and translates that file. Hermetic: the real
// examples tree is not consulted.
func crossPkg(t *testing.T, importPath, dep, src string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "gnovm", "stdlibs"), 0o755); err != nil {
		t.Fatal(err)
	}
	depDir := filepath.Join(root, "examples", filepath.FromSlash(importPath))
	if err := os.MkdirAll(depDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(depDir, "dep.gno"), []byte(dep), 0o644); err != nil {
		t.Fatal(err)
	}
	main := filepath.Join(root, "main.gno")
	if err := os.WriteFile(main, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GNOROOT", root)

	vpr, tr, err := translatePackage([]string{main}, false)
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	if got := tr.refusals(); len(got) > 0 {
		t.Fatalf("refused: %v", got)
	}
	return vpr
}

// A value-receiver method reached through a pointer copies the struct, so
// the call passes the fields. The struct's ADT is keyed by the qualified
// name and its heap fields by the bare one; reading them under one name
// either fails to type-check or -- worse -- reads fields nothing writes.
func TestValueReceiverOnImportedPointer(t *testing.T) {
	const dep = `package dep

type C struct {
	W int
	H int
}

func New(w, h int) *C { return &C{W: w, H: h} }

func (c C) Area() int { return c.W * c.H }
`
	const src = `package main

import "x/dep"

func f(w, h int) int {
	c := dep.New(w, h)
	return c.Area()
}
`
	vpr := crossPkg(t, "x/dep", dep, src)
	want := "dep_C_Area(dep_C_v_mk(c.dep_C_W, c.dep_C_H))"
	if !strings.Contains(vpr, want) {
		t.Errorf("want the receiver dereferenced as %s\ngot:\n%s", want, body(vpr, "method f("))
	}
	// The fields it reads must be the ones the file declares.
	for _, f := range []string{"field dep_C_W: Int", "field dep_C_H: Int"} {
		if !strings.Contains(vpr, f) {
			t.Errorf("missing %q", f)
		}
	}
}

// body returns the method starting with head, for a readable failure.
func body(vpr, head string) string {
	i := strings.Index(vpr, head)
	if i < 0 {
		return vpr
	}
	rest := vpr[i:]
	if j := strings.Index(rest, "\n}\n"); j >= 0 {
		return rest[:j+3]
	}
	return rest
}

// A method promoted through an embedded field belongs to that field, so the
// receiver has to be read out of the struct that embeds it. Passing the
// outer struct is not a type error in every shape -- where it types, it
// verifies a claim about the wrong object.
func TestPromotedThroughEmbeddedField(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{
			"an embedded value, reached through a value",
			"type In struct{ n int }\n" +
				"func (i In) Get() int { return i.n }\n" +
				"type Out struct{ In }\n" +
				"func f(o Out) int { return o.Get() }",
			"In_Get(o.Out_v_In)",
		},
		{
			"an embedded value, reached through a pointer",
			"type In struct{ n int }\n" +
				"func (i In) Get() int { return i.n }\n" +
				"type Out struct{ In }\n" +
				"func f(o *Out) int { return o.Get() }",
			"In_Get(o.Out_In)",
		},
		{
			"an embedded pointer, dereferenced for a value receiver",
			"type In struct{ n int }\n" +
				"func (i In) Get() int { return i.n }\n" +
				"type Out struct{ *In }\n" +
				"func f(o Out) int { return o.Get() }",
			"In_Get(In_v_mk(o.Out_v_In.In_n))",
		},
		{
			"a promoted pointer receiver on a struct that lives on the heap",
			"type In struct{ n int }\n" +
				"func (i *In) Set(k int) { i.n = k }\n" +
				"type Out struct{ *In }\n" +
				"func f(o Out) { o.Set(1) }",
			"In_Set_g(o_c.Out_In, 1)",
		},
		{
			"a promoted field, read through a value",
			"type In struct{ n int }\n" +
				"type Out struct {\n\tIn\n\tm int\n}\n" +
				"func f(o Out) int { return o.n }",
			"o.Out_v_In.In_v_n",
		},
		{
			"a promoted field, read through a pointer",
			"type In struct{ n int }\n" +
				"type Out struct {\n\tIn\n\tm int\n}\n" +
				"func f(o *Out) int { return o.n }",
			"o.Out_In.In_v_n",
		},
		{
			"a variadic call packs its arguments into the slice declared",
			"func sum(label string, xs ...int) int { return len(xs) }\n" +
				"func f() int { return sum(\"a\", 1, 2) }",
			"sum(Seq(97), tmp",
		},
		{
			"two levels of embedding",
			"type A struct{ n int }\n" +
				"func (a A) Get() int { return a.n }\n" +
				"type B struct{ A }\n" +
				"type C struct{ B }\n" +
				"func f(c C) int { return c.Get() }",
			"A_Get(c.C_v_B.B_v_A)",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "a.gno")
			if err := os.WriteFile(path, []byte("package a\n\n"+c.src+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			vpr, tr, err := translatePackage([]string{path}, false)
			if err != nil {
				t.Fatalf("translate: %v", err)
			}
			if got := tr.refusals(); len(got) > 0 {
				t.Fatalf("refused: %v", got)
			}
			if !strings.Contains(vpr, c.want) {
				t.Errorf("want %q\ngot:\n%s", c.want, body(vpr, "method f("))
			}
		})
	}
}

// Viper has no anonymous declarations, so a name the translator left empty
// is a parse error the backend reports a whole file for. A captured,
// assigned parameter produced one: the cell replaced its local copy and
// deleted the rename, and the copy was still emitted.
func TestNoNamelessDeclarations(t *testing.T) {
	srcs := map[string]string{
		"captured assigned parameter": "package a\n\n" +
			"type P struct{ q string }\n\n" +
			"func run(cb func(*P)) { cb(&P{}) }\n\n" +
			"func f(name string) {\n" +
			"\trun(func(p *P) {\n" +
			"\t\tname = name + \"x\"\n" +
			"\t\tp.q = name\n" +
			"\t})\n}\n",
	}
	for name, src := range srcs {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "a.gno")
			if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}
			vpr, _, err := translatePackage([]string{path}, false)
			if err != nil {
				t.Fatalf("translate: %v", err)
			}
			assertNamed(t, vpr)
		})
	}
	// Every golden too, so the check travels with the corpus.
	paths, err := filepath.Glob("testdata/**/*.vpr")
	if err != nil {
		t.Fatal(err)
	}
	more, _ := filepath.Glob("testdata/*.vpr")
	for _, p := range append(paths, more...) {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		t.Run(p, func(t *testing.T) { assertNamed(t, string(b)) })
	}
}

func assertNamed(t *testing.T, vpr string) {
	t.Helper()
	for i, line := range strings.Split(vpr, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "var :") || strings.HasPrefix(trimmed, ":=") {
			t.Errorf("line %d declares or assigns to nothing: %q", i+1, line)
		}
		// A declaration the body cannot refer to: uses go through
		// ident(), so a declaration that skipped it names a keyword.
		if name, _, ok := declaredName(line); ok && viperKeywords[name] {
			t.Errorf("line %d declares the Viper keyword %q: %q", i+1, name, line)
		}
	}
	if got := undeclaredCalls(vpr); len(got) > 0 {
		t.Errorf("calls what it never declares: %v", got)
	}
	if got := undeclaredFields(vpr); len(got) > 0 {
		t.Errorf("reads what it never declares: %v", got)
	}
	if got := arityMismatches(vpr); len(got) > 0 {
		t.Errorf("calls with the wrong number of arguments: %v", got)
	}
	if got := resultArity(vpr); len(got) > 0 {
		t.Errorf("binds the wrong number of results: %v", got)
	}
}

// A Gno variable whose name is a Viper keyword: the body reads the mangled
// name, so the declaration has to carry it too.
func TestKeywordNamedLocal(t *testing.T) {
	src := "package a\n\nfunc f(b bool) string {\n" +
		"\tvar fold string\n" +
		"\tif b {\n\t\tfold = \"-\"\n\t}\n" +
		"\treturn fold\n}\n"
	path := filepath.Join(t.TempDir(), "a.gno")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, _, err := translatePackage([]string{path}, false)
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	assertNamed(t, vpr)
	if !strings.Contains(vpr, "var fold_g:") {
		t.Errorf("want the declaration mangled\ngot:\n%s", body(vpr, "method f("))
	}
}

// A PARAMETER whose name is a Viper keyword, and which the body
// assigns. It gets a local copy, and the copy was initialised from
// the raw Gno name while the parameter itself was declared mangled:
// `label_l := label`, which does not parse. An unparseable file is
// the whole file -- r/gnoland/coins was one.
func TestKeywordNamedParameterIsAssigned(t *testing.T) {
	src := "package a\n\nfunc f(label string, up bool) string {\n" +
		"\tif up {\n\t\tlabel = label + \"!\"\n\t}\n" +
		"\treturn label\n}\n"
	path := filepath.Join(t.TempDir(), "a.gno")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, _, err := translatePackage([]string{path}, false)
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	assertNamed(t, vpr)
	if strings.Contains(vpr, ":= label\n") {
		t.Errorf("the copy reads the unmangled keyword\ngot:\n%s", body(vpr, "method f("))
	}
	if !strings.Contains(vpr, "label_l := label_g") {
		t.Errorf("want the copy to read the mangled parameter\ngot:\n%s", body(vpr, "method f("))
	}
}

// `func Render(string) string` names no parameter. Viper has no such
// thing, so `method Render(: Seq[Int])` does not parse and the whole
// file is lost -- r/sys/validators was. The abstract-declaration path
// handled it; the one that emits a body did not, which is the same
// two-ways-in shape as File and translatePackage.
func TestUnnamedParameterGetsAName(t *testing.T) {
	src := "package a\n\nfunc Render(string) int { return 1 }\n"
	path := filepath.Join(t.TempDir(), "a.gno")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, _, err := translatePackage([]string{path}, false)
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	if strings.Contains(vpr, "(: ") {
		t.Errorf("a parameter was emitted with no name:\n%s", body(vpr, "method Render("))
	}
	if !strings.Contains(vpr, "method Render(a0: Seq[Int])") {
		t.Errorf("want the parameter named\ngot:\n%s", body(vpr, "method Render("))
	}
}

// One type, one set of heap fields. Allocation named them by the qualified
// type and every selector by the bare one, so an imported struct had two:
// dep_C_W written by the allocation, C_W read back. Both are declared, so
// it type-checks, and the proof is about a program whose fields are
// write-only. The qualified name is the one kept, because the bare one is
// not unique -- p/sunspirit/md declares a Builder and imports another.
func TestImportedStructHasOneSetOfFields(t *testing.T) {
	const dep = `package dep

type C struct {
	W int
	H int
}
`
	const src = `package main

import "x/dep"

func make1() *dep.C { return &dep.C{W: 1, H: 2} }

func read1(c *dep.C) int { return c.W }
`
	vpr := crossPkg(t, "x/dep", dep, src)
	for _, want := range []string{"field dep_C_W: Int", "tmp0.dep_C_W := 1", "res0 := c.dep_C_W"} {
		if !strings.Contains(vpr, want) {
			t.Errorf("want %q\ngot:\n%s%s", want, body(vpr, "method make1("), body(vpr, "method read1("))
		}
	}
	if strings.Contains(vpr, "field C_W: Int") {
		t.Errorf("the heap field is declared twice, under both names:\n%s", body(vpr, "method make1("))
	}
}

// `n++` desugars to a synthetic 1 carrying n's own span, so one span holds
// both a literal and a variable. Which one go/types yields first is map
// order, so half the runs read the variable as the constant and emitted
// `1 := 1 + 1` -- a file the backend cannot parse, flakily.
func TestIncrementInAClosureReadsTheCapture(t *testing.T) {
	src := "package a\n\n" +
		"func visit(fn func() bool) { fn() }\n\n" +
		"func total() int {\n" +
		"\tn := 0\n" +
		"\tvisit(func() bool {\n\t\tn++\n\t\treturn false\n\t})\n" +
		"\treturn n\n}\n"
	path := filepath.Join(t.TempDir(), "a.gno")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	// Translated repeatedly: the fault was map order, so one run proves
	// little. Every run must agree, and agree on the right answer.
	var first string
	for i := 0; i < 12; i++ {
		vpr, _, err := translatePackage([]string{path}, false)
		if err != nil {
			t.Fatalf("translate: %v", err)
		}
		if i == 0 {
			first = vpr
		} else if vpr != first {
			t.Fatalf("run %d differs from run 0:\n%s\nvs\n%s",
				i, body(vpr, "method lit1("), body(first, "method lit1("))
		}
		assertNamed(t, vpr)
	}
	if !strings.Contains(first, "fval.lit1_env_n.ptr_Int := wrapI64(fval.lit1_env_n.ptr_Int + 1)") {
		t.Errorf("want the increment to read the captured field\ngot:\n%s", body(first, "method lit1("))
	}
	if strings.Contains(first, "1 := 1 + 1") {
		t.Errorf("the variable read as the synthetic literal:\n%s", body(first, "method lit1("))
	}
}

// A struct mentioned before it is declared -- by an interface method in the
// same file -- was registered twice: once by the use, once by the
// declaration. The declaration appended to the fields the use had
// registered, so a three-field struct held six, and the ADT was declared
// twice under one name.
func TestStructUsedBeforeItIsDeclared(t *testing.T) {
	src := "package a\n\n" +
		"type protocol interface {\n\tAdd(v Validator) error\n}\n\n" +
		"type Validator struct {\n\tAddress string\n\tPower   int\n}\n\n" +
		"func power(v Validator) int { return v.Power }\n"
	path := filepath.Join(t.TempDir(), "a.gno")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, _, err := translatePackage([]string{path}, false)
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	if n := strings.Count(vpr, "adt Validator_v {"); n != 1 {
		t.Errorf("want one Validator_v, got %d:\n%s", n, vpr[strings.Index(vpr, "adt Validator_v"):])
	}
	// Six fields for a struct with two is the same fault, seen from the
	// other side: the constructor would take three arguments too many.
	if strings.Contains(vpr, "Validator_v_Address: Seq[Int], Validator_v_Power: Int, Validator_v_Address") {
		t.Errorf("the field list was appended to rather than replaced")
	}
	assertNamed(t, vpr)
}

// A literal at the top of a function reads that function's frame and
// resolves everything; only one nested in another has a scope it cannot
// reach. These three shapes are NOT that, and refusing them cost twenty
// functions on the first attempt.
func TestLiteralsThatAreNotNestedCaptures(t *testing.T) {
	cases := []struct{ name, src string }{
		{
			"a range variable declared inside the literal",
			"type P struct{ xs []int }\nfunc run(cb func(*P)) {}\n" +
				"func f(xs []int) {\n\trun(func(p *P) {\n\t\tfor _, v := range xs {\n\t\t\t_ = v\n\t\t}\n\t})\n}",
		},
		{
			"a field name in a composite literal",
			"type K struct{ Key string }\nfunc run(cb func()) {}\n" +
				"func f(s string) {\n\trun(func() {\n\t\t_ = K{Key: s}\n\t})\n}",
		},
		{
			"a builtin",
			"func run(cb func()) {}\n" +
				"func f(xs []int) {\n\trun(func() {\n\t\t_ = len(xs)\n\t})\n}",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "a.gno")
			if err := os.WriteFile(path, []byte("package a\n\n"+c.src+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			_, tr, err := translatePackage([]string{path}, false)
			if err != nil {
				t.Fatalf("translate: %v", err)
			}
			for _, r := range tr.refusals() {
				if strings.Contains(r, "nested in another") {
					t.Errorf("refused a literal that resolves fine: %s", r)
				}
			}
		})
	}
}

// A struct value whose address is taken lives on the heap, so go/types
// still calls it a value while it IS a reference here. A value-receiver
// method then needs the fields read back out, exactly as through a real
// pointer -- p/nt/treasury built a table, appended to it through a pointer
// receiver, and then asked for its String().
func TestValueReceiverOnABoxedStruct(t *testing.T) {
	const dep = `package dep

type Table struct {
	Headers int
	Rows    int
}

func (t *Table) Append(n int) { t.Rows = t.Rows + n }

func (t Table) String() int { return t.Rows }
`
	const src = `package main

import "x/dep"

func f() int {
	tbl := dep.Table{Headers: 1}
	tbl.Append(2)
	return tbl.String()
}
`
	vpr := crossPkg(t, "x/dep", dep, src)
	want := "dep_Table_String(dep_Table_v_mk(tbl_c.dep_Table_Headers, tbl_c.dep_Table_Rows))"
	if !strings.Contains(vpr, want) {
		t.Errorf("want %q\ngot:\n%s", want, body(vpr, "method f("))
	}
}

// A field whose address is taken somewhere holds a reference to a heap
// object. Assignment already allocated one for a value written into it; a
// composite literal stored the ADT instead, putting a dep_U_v where a Ref
// was declared -- which cost p/onbloc/int256 the whole file.
func TestLiteralIntoAReferenceHeldField(t *testing.T) {
	const dep = `package dep

type U struct{ n int }

func NewU(n int) *U { return &U{n: n} }

func (u *U) Bump() { u.n = u.n + 1 }
`
	const src = `package main

import "x/dep"

type Holder struct {
	value dep.U
}

func take(h *Holder) { h.value.Bump() }

func one() *Holder { return &Holder{value: *dep.NewU(1)} }
`
	vpr := crossPkg(t, "x/dep", dep, src)
	if !strings.Contains(vpr, "field Holder_value: Ref") {
		t.Fatalf("expected the field to hold a reference:\n%s", vpr[strings.Index(vpr, "field Holder_value"):])
	}
	b := body(vpr, "method one(")
	if !strings.Contains(b, "new(dep_U_n)") {
		t.Errorf("want a fresh object allocated for the value\ngot:\n%s", b)
	}
	if strings.Contains(b, "Holder_value := dep_U_v_mk") {
		t.Errorf("stored the ADT where a reference is declared\ngot:\n%s", b)
	}
}

// TestOneFileTwoEntryPoints pins that `File` and `translatePackage`
// answer the same. They are two ways into the same two passes, and
// when `File` skipped the second one the measure ran a translator no
// user ran: it reported "insufficient permission" for every function
// that assigns a package-level variable, because nothing granted it.
func TestOneFileTwoEntryPoints(t *testing.T) {
	for _, src := range []string{
		"testdata/globals.gno",    // globals, so the second pass matters
		"testdata/reentrancy.gno", // a dynamic call, so the havoc matters
		"testdata/basics.gno",     // neither, so it must still agree
	} {
		viaPkg, tr, err := translatePackage([]string{src}, false)
		if err != nil {
			t.Fatalf("%s: %v", src, err)
		}
		b, err := os.ReadFile(src)
		if err != nil {
			t.Fatal(err)
		}
		one := newTranslator(string(b), checkTypes(src, b))
		one.pkg = packageName(b)
		fs := token.NewFileSet()
		astFile, perr := parser.ParseFile(fs, src, b, parser.ParseComments)
		if perr != nil {
			t.Fatalf("%s: %v", src, perr)
		}
		node, isFile := gnolang.Go2Gno(fs, astFile, astFile.Comments).(*gnolang.FileNode)
		if !isFile {
			t.Fatalf("%s: not a Gno file", src)
		}
		viaFile := one.File(node, filepath.Base(src))
		if viaFile != viaPkg {
			t.Errorf("%s: File and translatePackage disagree", src)
		}
		if len(one.refusals()) != len(tr.refusals()) {
			t.Errorf("%s: File left %d refusals, translatePackage %d",
				src, len(one.refusals()), len(tr.refusals()))
		}
	}
}
