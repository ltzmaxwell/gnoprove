package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
	vmtest "github.com/gnolang/gno/gnovm/pkg/test"
)

// The files of a folder are the package the VM reads from it.
func TestPackageFilesAsTheVMReadsThem(t *testing.T) {
	for _, name := range []string{
		"b.gno", "b_test.gno", "b_filetest.gno", "z_0_filetest.gno", ".b.gno", ".b_test.gno", "_b.gno", "b.spec.gno", "b_test_x.gno",
		"test.gno", "_test.gno", "filetest.gno", "_filetest.gno", "bfiletest.gno", "B.gno", "B_TEST.gno", "b_test.GNO", "b.GNO", "b.gno.txt",
		"b.go", "gno", ".gno", "b_tests.gno", "sub/b.gno", "filetests/b.gno", "filetests/b_filetest.gno", "b.test.gno", "b-c.gno", "b1.gno",
	} {
		dir := t.TempDir()
		put := func(name, body string) {
			at := filepath.Join(dir, name)
			if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(at, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		put("a.gno", "package a\n\nfunc F() int { return 1 }\n")
		put("gnomod.toml", "module = \"gno.land/p/demo/a\"\ngno = \"0.9\"\n")
		put(name, "package a\n\nfunc G() int { return 2 }\n")

		mpkg, err := gnolang.ReadMemPackage(dir, "gno.land/p/demo/a", gnolang.MPUserProd)
		if err != nil {
			t.Logf("%s: the VM does not read the folder: %v", name, err)
			continue
		}
		var want, got []string
		for _, f := range mpkg.Files {
			if strings.HasSuffix(f.Name, ".gno") {
				want = append(want, f.Name)
			}
		}
		paths, err := inputFiles(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range paths {
			got = append(got, filepath.Base(p))
		}
		slices.Sort(want)
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("%s: read %q, the VM reads %q", name, got, want)
		}
	}
}

// A file test's path is what the VM's own reader of its comment lines finds.
func TestPathLineAsTheVMReadsIt(t *testing.T) {
	const pkg = "package a\n\nfunc main() {}\n"
	for _, src := range []string{
		"// PKGPATH: gno.land/r/demo/a\n" + pkg,
		"//PKGPATH: gno.land/r/demo/a\n" + pkg,
		"//  PKGPATH: gno.land/r/demo/a\n" + pkg,
		"// PKGPATH:gno.land/r/demo/a\n" + pkg,
		"// PKGPATH : gno.land/r/demo/a\n" + pkg,
		"// pkgpath: gno.land/r/demo/a\n" + pkg,
		"// Pkgpath: gno.land/r/demo/a\n" + pkg,
		" // PKGPATH: gno.land/r/demo/a\n" + pkg,
		"\t// PKGPATH: gno.land/r/demo/a\n" + pkg,
		"/* PKGPATH: gno.land/r/demo/a */\n" + pkg,
		"/*\n// PKGPATH: gno.land/r/demo/a\n*/\n" + pkg,
		"// PKGPATH: gno.land/r/demo/a  \n" + pkg,
		"// PKGPATH: \n" + pkg,
		"// PKGPATH:\n" + pkg,
		"// a program\n// PKGPATH: gno.land/r/demo/a\n" + pkg,
		"// a program\n\n// PKGPATH: gno.land/r/demo/a\n" + pkg,
		"// PKGPATH: gno.land/r/demo/a\n// PKGPATH: gno.land/r/demo/b\n" + pkg,
		"// SEND: 1ugnot\n// PKGPATH: gno.land/r/demo/a\n" + pkg,
		"// MAXALLOC: 100\n// PKGPATH: gno.land/r/demo/a\n" + pkg,
		"// SEND:\n// PKGPATH: gno.land/r/demo/a\n" + pkg,
		"// SEND: \n// PKGPATH: gno.land/r/demo/a\n" + pkg,
		"// PKGPATH:\n// gno.land/r/demo/b\n" + pkg,
		"// PKGPATH:\n// PKGPATH: gno.land/r/demo/b\n" + pkg,
		"// PKGPATH:\n\n// PKGPATH: gno.land/r/demo/b\n" + pkg,
		"// Output:\n// PKGPATH: gno.land/r/demo/a\n" + pkg,
		"// TODO: more\n// PKGPATH: gno.land/r/demo/a\n" + pkg,
		pkg + "\n// PKGPATH: gno.land/r/demo/a\n",
		pkg + "// PKGPATH: gno.land/r/demo/a\n",
		"// PKGPATH: gno.land/r/demo/a\r\n" + pkg,
		"// PKGPATH: gno.land/r/demo/a // mine\n" + pkg,
		"// PKGPATH: 'gno.land/r/demo/a'\n" + pkg,
		pkg,
	} {
		dirs, err := vmtest.ParseDirectives(strings.NewReader(src))
		if err != nil {
			t.Fatal(err)
		}
		if got, want := pathLine("a_filetest.gno", src), dirs.FirstDefault(vmtest.DirectivePkgPath, ""); got != want {
			t.Errorf("%q: read %q, the VM reads %q", src, got, want)
		}
	}
}

// What a folder says twice and differently is refused, and the module file
// counts for every file of its folder.
func TestPackagePathOfAFolder(t *testing.T) {
	const r, p = "gno.land/r/demo/a", "gno.land/p/demo/a"
	line := func(path string) string { return "// PKGPATH: " + path + "\n" }
	for _, c := range []struct {
		name, mod, a, b string
		want            string // "" is refused
	}{
		{"all agree", r, line(r), line(r), r},
		{"the module file alone", r, "", "", r},
		{"one line alone", "", "", line(r), r},
		{"a line and the module file", p, line(r), "", ""},
		{"two lines", "", line(r), line(p), ""},
		{"a line the VM takes for prose", p, "// a program\n" + line(r), "", ""},
	} {
		dir := t.TempDir()
		write := func(name, body string) {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if c.mod != "" {
			write("gnomod.toml", "module = \""+c.mod+"\"\ngno = \"0.9\"\n")
		}
		write("a.gno", c.a+"package a\n\nfunc F() int { return 1 }\n")
		write("b.gno", c.b+"package a\n\nfunc G() int { return 2 }\n")
		paths, err := inputFiles(dir)
		if err != nil {
			t.Fatal(err)
		}
		_, tr, err := translatePackage(paths, false)
		if c.want == "" {
			if err == nil || !strings.Contains(err.Error(), "unsupported") {
				t.Errorf("%s: not refused: %v", c.name, err)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
		} else if got := tr.ownPath(); got != c.want {
			t.Errorf("%s: read as %q, want %q", c.name, got, c.want)
		}
	}
}

// Two package names in one folder are no package.
func TestTwoPackageNamesRefused(t *testing.T) {
	dir := t.TempDir()
	var paths []string
	for name, body := range map[string]string{"a.gno": "package a\n", "b.gno": "package b\n"} {
		at := filepath.Join(dir, name)
		if err := os.WriteFile(at, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, at)
	}
	slices.Sort(paths)
	if _, _, err := translatePackage(paths, false); err == nil || !strings.Contains(err.Error(), "unsupported") {
		t.Errorf("not refused: %v", err)
	}
}

// Words in a comment are not the package clause.
func TestPackageNameFromTheClause(t *testing.T) {
	for src, want := range map[string]string{
		"package a\n":                            "a",
		"/*\npackage b\n*/\npackage a\n":         "a",
		"// package b\npackage a\n":              "a",
		"package /* b */ a\n":                    "a",
		"package\n\ta\n":                         "a",
		"package a; func F() {}\n":               "a",
		"func F() {}\n":                          "main",
		"/* x */ package a // package b\n\n\n\n": "a",
	} {
		if got := packageName([]byte(src)); got != want {
			t.Errorf("%q: %q, want %q", src, got, want)
		}
	}
}
