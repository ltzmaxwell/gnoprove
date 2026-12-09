package main

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

// TestEveryModuleIsExercised is the coverage check behind the library: a
// module nothing uses is a module nothing proves, and the golden sweep
// would not notice it rotting.
func TestEveryModuleIsExercised(t *testing.T) {
	used := map[string]bool{}
	// A replayed realm's source counts: its certificate is re-checked. These
	// are the whole-package sources under corpus, proved by directory.
	replayed := []string{
		"corpus/gno.land/r/gnoland/blog/blog.gno",
		"corpus/gno.land/r/gnoland/blog/gnoblog.gno",
		"corpus/gno.land/r/gnoland/blog/util.gno",
		"corpus/gno.land/r/gnoland/wugnot/wugnot.gno",
		"corpus/gno.land/r/gov/dao/dao.gno",
		"corpus/gno.land/r/gov/dao/types.gno",
	}
	if wave1Specs, err := filepath.Glob("examples/wave1/specs/*.spec.gno"); err == nil {
		replayed = append(replayed, wave1Specs...)
	}
	if wave2Specs, err := filepath.Glob("examples/wave2/specs/*.spec.gno"); err == nil {
		replayed = append(replayed, wave2Specs...)
	}
	if wave3Specs, err := filepath.Glob("examples/wave3/specs/*.spec.gno"); err == nil {
		replayed = append(replayed, wave3Specs...)
	}
	if wave4Specs, err := filepath.Glob("examples/wave4/specs/*.spec.gno"); err == nil {
		replayed = append(replayed, wave4Specs...)
	}
	if wave5Specs, err := filepath.Glob("examples/wave5/specs/*.spec.gno"); err == nil {
		replayed = append(replayed, wave5Specs...)
	}
	if wave6Specs, err := filepath.Glob("examples/wave6/specs/*.spec.gno"); err == nil {
		replayed = append(replayed, wave6Specs...)
	}
	if wave7Specs, err := filepath.Glob("examples/wave7/specs/*.spec.gno"); err == nil {
		replayed = append(replayed, wave7Specs...)
	}
	allFiles := append(gnoFiles(t), allCorpusExcerpts()...)
	for _, gno := range append(allFiles, replayed...) {
		src, err := os.ReadFile(gno)
		if err != nil {
			t.Fatal(err)
		}
		tr := newTranslator(string(src), nil)
		tr.lines = strings.Split(string(src), "\n")
		var names []string
		names = append(names, tr.specImports()...)
		fset := token.NewFileSet()
		if af, err := parser.ParseFile(fset, gno, src, parser.ParseComments); err == nil {
			if fn, ok := gnolang.Go2Gno(fset, af, af.Comments).(*gnolang.FileNode); ok {
				names = append(names, impliedModules(fn)...)
			}
		}
		for _, name := range names {
			seen := map[string]bool{}
			expandSpec(tr, []string{name}, seen)
			for m := range seen {
				used[m] = true
			}
		}
	}
	for _, m := range specModules() {
		if !used[m] {
			t.Errorf("no file uses specification module %q", m)
		}
	}
}

// TestUseIsTransitiveAndOnce pins the two things a caller depends on:
// avl/ledger pulls std/address in behind it, and a module declared once
// stays declared once however many files ask for it.
func TestUseIsTransitiveAndOnce(t *testing.T) {
	seen := map[string]bool{}
	first, errs := expandSpec(nil, []string{"avl/ledger"}, seen)
	if len(errs) != 0 {
		t.Fatalf("expand: %v", errs)
	}
	if !seen["std/address"] {
		t.Error("avl/ledger did not pull in std/address")
	}
	if !strings.Contains(strings.Join(first, "\n"), "IsValid") {
		t.Error("std/address contributed no declarations")
	}
	second, _ := expandSpec(nil, []string{"avl/ledger", "std/address"}, seen)
	if len(second) != 0 {
		t.Errorf("a second file re-declared the module: %v", second)
	}
}

// TestDependencyComesFirst: a module's declarations may name what the
// module it uses declares, so they have to be emitted before it.
func TestDependencyComesFirst(t *testing.T) {
	decls, _ := expandSpec(nil, []string{"avl/ledger"}, map[string]bool{})
	text := strings.Join(decls, "\n")
	addr, ledger := strings.Index(text, "---- std/address ----"), strings.Index(text, "---- avl/ledger ----")
	if addr < 0 || ledger < 0 {
		t.Fatalf("a banner is missing:\n%s", text)
	}
	if addr > ledger {
		t.Error("std/address was declared after the module that uses it")
	}
}

func TestUnknownModuleIsNamed(t *testing.T) {
	_, errs := expandSpec(nil, []string{"avl/nosuch"}, map[string]bool{})
	if len(errs) != 1 || !strings.Contains(errs[0].Error(), "avl/nosuch") {
		t.Fatalf("want one error naming the module, got %v", errs)
	}
}

func TestCycleIsReportedNotHung(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("a.spec", "use \"b\"\n")
	write("b.spec", "use \"a\"\n")
	defer func(old string) { userSpeclib = old }(userSpeclib)
	userSpeclib = dir

	_, errs := expandSpec(nil, []string{"a"}, map[string]bool{})
	if len(errs) != 1 || !strings.Contains(errs[0].Error(), "uses itself") {
		t.Fatalf("want one cycle error, got %v", errs)
	}
}

// TestUserLibraryWins: -speclib is how a project writes modules of its own,
// so a name it defines has to beat the shipped one.
func TestUserLibraryWins(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "std"), 0o755); err != nil {
		t.Fatal(err)
	}
	body := "// mine\n\nassume pure func (a address) IsValid() bool\n  ensures result\n"
	if err := os.WriteFile(filepath.Join(dir, "std", "address.spec"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	defer func(old string) { userSpeclib = old }(userSpeclib)
	userSpeclib = dir

	decls, errs := expandSpec(nil, []string{"std/address"}, map[string]bool{})
	if len(errs) != 0 {
		t.Fatalf("expand: %v", errs)
	}
	text := strings.Join(decls, "\n")
	if !strings.Contains(text, "ensures result") {
		t.Errorf("the shipped module was used instead of the project's:\n%s", text)
	}
	if strings.Contains(text, "String()") {
		t.Error("the shipped module was merged into the project's, not replaced by it")
	}
}

// TestUseIsNotAContract: a `use` clause may sit anywhere, including right
// above a function, where the contract collector would otherwise read it
// as one of that function's clauses.
func TestUseIsNotAContract(t *testing.T) {
	src := "package p\n\n// @ use \"std/address\"\n// @ ensures res0 >= 0\nfunc f() int { return 0 }\n"
	tr := newTranslator(src, nil)
	tr.lines = strings.Split(src, "\n")
	if got := tr.specImports(); len(got) != 1 || got[0] != "std/address" {
		t.Fatalf("specImports: %v", got)
	}
	got := tr.annotationsAbove(5)
	if len(got) != 1 || got[0] != "ensures res0 >= 0" {
		t.Errorf("the use clause leaked into the contract: %v", got)
	}
}

func TestModuleNameIsNotAPath(t *testing.T) {
	for _, bad := range []string{"../secret", "/etc/passwd", "", "a/../../b"} {
		if _, err := specModule(bad); err == nil {
			t.Errorf("%q was accepted as a module name", bad)
		}
	}
}

// A std/* module applies to a file that imports its package, without a
// `use`, and once only when the file also writes the `use`; a package of
// the same name outside the standard library does not bring it in.
func TestStdModuleFollowsTheImport(t *testing.T) {
	body := "\nfunc f(s string) bool {\n\treturn strings.Contains(s, \"x\")\n}\n"
	cases := map[string]struct {
		src  string
		want int
	}{
		"implied":  {"package p\n\nimport \"strings\"\n" + body, 1},
		"explicit": {"package p\n\nimport \"strings\"\n\n// @ use \"std/strings\"\n" + body, 1},
		"unused":   {"package p\n\nfunc g() int {\n\treturn 1\n}\n", 0},
	}
	for name, c := range cases {
		dir := t.TempDir()
		path := filepath.Join(dir, "p.gno")
		if err := os.WriteFile(path, []byte(c.src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{path}, false)
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Count(vpr, "\nfunction strings_Contains("); got != c.want {
			t.Errorf("%s: strings_Contains declared %d times, want %d", name, got, c.want)
		}
		if c.want == 1 && !slices.Contains(tr.oracleChecked, "strings_Contains") {
			t.Errorf("%s: strings_Contains is not on the tested side: %v", name, tr.oracleChecked)
		}
	}
	if got := impliedModules(&gnolang.FileNode{Decls: gnolang.Decls{
		&gnolang.ImportDecl{PkgPath: "gno.land/p/nt/strings"},
		&gnolang.ImportDecl{PkgPath: "math/overflow"},
	}}); !slices.Equal(got, []string{"std/overflow"}) {
		t.Errorf("impliedModules = %v, want [std/overflow]", got)
	}
	for path, want := range map[string][]string{
		"gno.land/p/nt/avl/v0":      {"avl/ledger"},
		"gno.land/p/nt/avl":         {"avl/ledger"},
		"gno.land/p/nt/avl/v0/node": nil,
		"gno.land/p/nt/ufmt/v0":     nil,
	} {
		got := impliedModules(&gnolang.FileNode{Decls: gnolang.Decls{&gnolang.ImportDecl{PkgPath: path}}})
		if !slices.Equal(got, want) {
			t.Errorf("impliedModules(%s) = %v, want %v", path, got, want)
		}
	}
}
