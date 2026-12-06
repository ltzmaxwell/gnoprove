package main

import (
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// Every method head is accounted for, and the three bodied cases read
// differently: a measure, a bare `decreases`, and no clause at all.
func TestTerminatesWording(t *testing.T) {
	vpr := `method measured(a: Seq[Int])
  requires |a| >= 0
  decreases |a|
{
}

method oneStepped()
decreases
{
}

method unbounded(n: Int)
  ensures true
{
}

method stub(a: Int) returns (res0: Bool)

function after(): Int
  decreases
{ 0 }
`
	want := []string{
		"after: (no measure: terminates in one step)",
		"measured: |a|",
		"oneStepped: (no measure: terminates in one step)",
		"stub: no body, so nothing checks it terminates (an assumed or external stub)",
		"unbounded: NO TERMINATION PROOF (no decreases clause; proved only if it returns)",
	}
	if got := measuresOf(vpr); !reflect.DeepEqual(got, want) {
		t.Errorf("measuresOf:\n got %q\nwant %q", got, want)
	}
	line := terminatesLine(measuresOf(vpr))
	if !strings.Contains(line, "every Viper method and function") {
		t.Errorf("the line does not say Viper functions are in it: %q", line)
	}
}

func TestOwnablePremiseSplit(t *testing.T) {
	_, tr, err := translatePackage([]string{"corpus/gno.land/p/nt/ownable/v0/ownable_excerpt.gno"}, false)
	if err != nil {
		t.Fatal(err)
	}
	tested := []string{"gno0p9_realm_IsCode", "gno0p9_realm_IsUserCall", "gno0p9_realm_IsUser", "gno0p9_address_String", "chain_Emit"}
	for _, want := range tested {
		if !slices.Contains(tr.oracleChecked, want) {
			t.Errorf("tested by the oracle missing %q: got %q", want, tr.oracleChecked)
		}
	}
	for _, p := range []string{"gno0p9_realm_IsCurrent",
		"ErrUnauthorized is not nil (errors.New never returns it)"} {
		if !slices.Contains(tr.premises, p) {
			t.Errorf("%s is not on the side nothing checks: %q", p, tr.premises)
		}
	}
	line := premisesLine(tr.oracleChecked, tr.premises)
	checked, unchecked, _ := strings.Cut(line, "nothing checks them:")
	if !strings.Contains(checked, "check-premises.sh") || strings.Contains(checked, "IsCurrent") ||
		!strings.Contains(unchecked, "IsCurrent") {
		t.Errorf("PREMISES line splits the wrong way: %q", line)
	}
}

func TestVerdictRowsAccountForEveryFile(t *testing.T) {
	// The three internal faults the m8 measure found were counted and
	// never printed, so the table summed to 107 of 109 translated.
	got := strings.Join(verdictRows(map[string]int{
		"well-formed (and verifies)":                                     47,
		"well-formed (verification failures, as expected without specs)": 26,
		"ill-typed":      33,
		"backend failed": 1,
		internalFault:    2,
	}, 109), "\n")
	if !strings.Contains(got, "2  internal fault") {
		t.Errorf("internal faults not reported:\n%s", got)
	}
	if strings.Contains(got, "unaccounted") {
		t.Errorf("rows sum to the files, but said otherwise:\n%s", got)
	}
}

func TestVerdictRowsNameAGap(t *testing.T) {
	got := strings.Join(verdictRows(map[string]int{"ill-typed": 1}, 3), "\n")
	if !strings.Contains(got, "2  unaccounted for") {
		t.Errorf("a two-file gap went unreported:\n%s", got)
	}
}

func TestVerdictRowsPrintAnUnknownCategory(t *testing.T) {
	got := strings.Join(verdictRows(map[string]int{"something new": 4}, 4), "\n")
	if !strings.Contains(got, "4  something new") {
		t.Errorf("a category added later vanished:\n%s", got)
	}
}

// -report translates each file alone, yet a module one file's import implies
// covers its siblings: b.gno reads a tree whose avl import is in a.gno.
func TestReportImpliesModulesPackageWide(t *testing.T) {
	root := t.TempDir()
	avlDir := filepath.Join(root, "examples", "gno.land", "p", "nt", "avl", "v0")
	dir := filepath.Join(root, "demo")
	for _, d := range []string{filepath.Join(root, "gnovm", "stdlibs"), avlDir, dir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	files := map[string]string{
		filepath.Join(avlDir, "tree.gno"): "package avl\n\ntype Tree struct{ n int }\n\ntype IterCbFn func(key string, value any) bool\n\n" +
			"func (t *Tree) Has(key string) bool { return t.n > 0 }\n",
		filepath.Join(dir, "a.gno"): "package demo\n\nimport \"gno.land/p/nt/avl/v0\"\n\n" +
			"type Holder struct {\n\ttree avl.Tree\n}\n",
		filepath.Join(dir, "b.gno"): "package demo\n\n" +
			"func (h Holder) has(k string) bool {\n\treturn h.tree.Has(k)\n}\n",
	}
	for p, src := range files {
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("GNOROOT", root)
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	saved := os.Stdout
	os.Stdout = w
	report(dir, false, "", "", false, false)
	os.Stdout = saved
	w.Close()
	out, _ := io.ReadAll(r)
	if strings.Contains(string(out), "holds avl.Tree") || !strings.Contains(string(out), "translated:  2") {
		t.Errorf("b.gno should translate with a.gno's implied module:\n%s", out)
	}
}

// A directory implies modules only when it is one package; then the union.
func TestDirImpliedOnePackage(t *testing.T) {
	write := func(dir, name, src string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	a := "package p\n\nimport \"gno.land/p/nt/avl/v0\"\n\nvar _ avl.Tree\n"
	b := "package p\n\nimport \"strconv\"\n\nvar _ = strconv.Itoa\n"

	mixed := t.TempDir()
	write(mixed, "a.gno", a)
	write(mixed, "b.gno", strings.Replace(b, "package p", "package q", 1))
	if got := dirImplied(mixed); len(got) != 0 {
		t.Errorf("two packages: got %q, want nothing", got)
	}

	one := t.TempDir()
	write(one, "a.gno", a)
	write(one, "b.gno", b)
	got := dirImplied(one)
	if !slices.Contains(got, "avl/ledger") || !slices.Contains(got, "std/strconv") {
		t.Errorf("one package: got %q, want avl/ledger and std/strconv", got)
	}
}

// A single file sees the modules its package siblings' imports imply.
func TestSingleFileSiblingImplied(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.gno"), []byte("package p\n\nimport \"gno.land/p/nt/avl/v0\"\n\nvar _ avl.Tree\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	b := filepath.Join(dir, "b.gno")
	if err := os.WriteFile(b, []byte("package p\n\nfunc F(x int) int { return x }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, _, err := translatePackage([]string{b}, false)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(vpr, "// ---- avl/ledger ----") != 1 {
		t.Errorf("b.gno alone does not declare avl/ledger once:\n%s", vpr)
	}
}

// The scripts pick up the Linux Z3 get-z3.sh fetches, and the quickstart
// fetches it in one command while staying short.
func TestScriptsUseHostZ3(t *testing.T) {
	for _, f := range []string{"scripts/measure.sh", "scripts/check-quickstart.sh", "scripts/check-faults.sh"} {
		b, err := os.ReadFile(f)
		if err != nil || !strings.Contains(string(b), "GNOPROVE_Z3:-$HOME/.gnoprove/z3") || !strings.Contains(string(b), "-z3 ") {
			t.Errorf("%s: does not pass the fetched Z3 (%v)", f, err)
		}
	}
	b, err := os.ReadFile("docs/guide.md")
	if err != nil {
		t.Fatal(err)
	}
	sec := strings.SplitN(string(b), "## Try it", 2)[1]
	sec = "## Try it" + sec[:strings.Index(sec, "\n## ")+1]
	// The walk is what must stay short; the Install subsection follows it.
	if i := strings.Index(sec, "\n### "); i >= 0 {
		sec = sec[:i+1]
	}
	want := "$ sh get-z3.sh\nget-z3: z3 5.3.3 at ~/.gnoprove/z3/bin\n"
	if n := strings.Count(sec, "\n"); n > 25 || !strings.Contains(sec, want) ||
		strings.Index(sec, want) > strings.Index(sec, "go build") {
		t.Errorf("Try it: %d lines, or no get-z3 step before the build", n)
	}
}

func TestRankReasonsTotal(t *testing.T) {
	got := rankReasons(map[string]int{"b": 1, "a": 1, "c": 2})
	if got[0].reason != "c" || got[1].reason != "a" || got[2].reason != "b" {
		t.Errorf("rankReasons = %v, want c, a, b", got)
	}
}
