package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A real pure function whose name is the Viper field of a written global
// must stay a call. The old guard compared the raw name to a map keyed by
// the emitted name, so glob_result_g() became globals().glob_result_g.
func TestGlobalFieldCallDoesNotShadowRealFunction(t *testing.T) {
	const src = `package a

var result int

func init() { result = 5 }

// @ pure
func glob_result_g() int { return 42 }

// @ ensures res0 == glob_result_g()
func f() (res0 int) { return result }
`
	path := filepath.Join(t.TempDir(), "a.gno")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, _, err := translatePackage([]string{path}, false)
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	if !ensuresLine(vpr, "res0 == glob_result_g_g()") {
		t.Errorf("the clause does not call the real function glob_result_g_g():\n%s", vpr)
	}
	if ensuresLine(vpr, "res0 == globals().glob_result_g") {
		t.Errorf("the clause reads the field of the written global result:\n%s", vpr)
	}
}

// A sibling file's real function is in the package scope go/types loads,
// but not in the translator's declared set. Translating a.gno alone must
// not read glob_X() as the field of the written global X.
func TestSiblingFunctionIsNotAGlobalField(t *testing.T) {
	dir := t.TempDir()
	a := `package a

var X int

func init() { X = 5 }

// @ ensures res0 == glob_X()
func F() (res0 int) { return X }
`
	b := `package a

// @ pure
func glob_X() int { return 42 }
`
	if err := os.WriteFile(filepath.Join(dir, "a.gno"), []byte(a), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "b.gno"), []byte(b), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, _, err := translatePackage([]string{filepath.Join(dir, "a.gno")}, false)
	if err != nil {
		if !strings.Contains(err.Error(), "never declares") {
			t.Fatalf("refused for another reason: %v", err)
		}
		return
	}
	if ensuresLine(vpr, "res0 == globals().glob_X") {
		t.Errorf("the clause reads the field of the written global X:\n%s", vpr)
	}
}

// A ghost `pure func` naming the field of a written global is callable and
// must shadow the field-read sugar, or the clause proves a different program.
func TestGhostPureFuncShadowsGlobalField(t *testing.T) {
	for _, body := range []string{"{ 42 }", ""} {
		src := `package a

var result int

func init() { result = 5 }

/*@
pure func glob_result_g() int ` + body + `
@*/

// @ ensures res0 == glob_result_g()
func f() (res0 int) { return result }
`
		path := filepath.Join(t.TempDir(), "a.gno")
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, _, err := translatePackage([]string{path}, false)
		if err != nil {
			continue // a refusal is honest; the sugar is the unsound answer
		}
		if ensuresLine(vpr, "res0 == globals().glob_result_g") {
			t.Errorf("ghost func %q: the clause reads the field of the written global result:\n%s", body, vpr)
		}
		if !ensuresLine(vpr, "glob_result_g_g()") {
			t.Errorf("ghost func %q: the clause does not call the ghost function:\n%s", body, vpr)
		}
	}
}

// A package-scope non-function object is not callable, so it must not shadow
// glob_X() the way a real function does: only a *types.Func can.
func TestNonFuncScopeObjectDoesNotShadowGlobalField(t *testing.T) {
	decls := map[string]string{
		"var":   "var glob_X int",
		"type":  "type glob_X int",
		"const": "const glob_X = 7",
	}
	for kind, decl := range decls {
		src := `package a

var X int

` + decl + `

func init() { X = 5 }

// @ ensures res0 == glob_X()
func f() (res0 int) { return X }
`
		path := filepath.Join(t.TempDir(), "a.gno")
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, _, err := translatePackage([]string{path}, false)
		if err != nil {
			t.Errorf("%s glob_X blocks the field read: %v", kind, err)
			continue
		}
		if !ensuresLine(vpr, "res0 == globals().glob_X") {
			t.Errorf("%s glob_X: the clause does not read the written global X:\n%s", kind, vpr)
		}
	}
}

// A ghost a sibling file declares is callable package-wide. Translating
// a.gno alone must not read glob_result_g() as the field of the written
// global result: the ghost call is emitted, and the structural check then
// refuses it because this file never declares that function (T179 F-A').
func TestSiblingGhostShadowsGlobalField(t *testing.T) {
	dir := t.TempDir()
	a := `package a

var result int

func init() { result = 5 }

// @ ensures res0 == glob_result_g()
func F() (res0 int) { return result }
`
	b := `package a

/*@
pure func glob_result_g() int { 42 }
@*/
`
	aw := filepath.Join(dir, "a.gno")
	if err := os.WriteFile(aw, []byte(a), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "b.gno"), []byte(b), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, _, err := translatePackage([]string{aw}, false)
	if err != nil {
		if !strings.Contains(err.Error(), "never declares") {
			t.Fatalf("refused for another reason: %v", err)
		}
		return
	}
	if ensuresLine(vpr, "res0 == globals().glob_result_g") {
		t.Errorf("the sibling ghost lost to the sugar:\n%s", vpr)
	}
	if !ensuresLine(vpr, "glob_result_g_g()") {
		t.Errorf("the clause does not call the sibling ghost:\n%s", vpr)
	}
}

// The ghost namespace is package-wide before any ghost body is translated,
// so a caller in one file and its callee in another mean the same thing in
// either file order (T179 F-D).
func TestGhostNameIsPackageWideAcrossFileOrder(t *testing.T) {
	caller := `package a

/*@
pure func caller() int { glob_result_g() }
@*/
`
	callee := `package a

/*@
pure func glob_result_g() int { 42 }
@*/
`
	for _, reverse := range []bool{false, true} {
		dir := t.TempDir()
		cw := filepath.Join(dir, "a.gno")
		gw := filepath.Join(dir, "b.gno")
		if err := os.WriteFile(cw, []byte(caller), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(gw, []byte(callee), 0o644); err != nil {
			t.Fatal(err)
		}
		paths := []string{cw, gw}
		if reverse {
			paths = []string{gw, cw}
		}
		vpr, _, err := translatePackage(paths, false)
		if err != nil {
			t.Fatalf("reverse=%v: %v", reverse, err)
		}
		if strings.Contains(functionBody(vpr, "caller"), "globals().glob_result_g") {
			t.Errorf("reverse=%v: caller reads the global field:\n%s", reverse, vpr)
		}
		if !strings.Contains(functionBody(vpr, "caller"), "glob_result_g_g()") {
			t.Errorf("reverse=%v: caller does not call the callee ghost:\n%s", reverse, vpr)
		}
	}
}

// The written-global field-read sugar itself is untouched.
func TestOwnableInitStillReadsGlobalField(t *testing.T) {
	vpr, _, err := translatePackage([]string{"testdata/ownable-init.gno"}, false)
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	if !ensuresLine(vpr, "Owned(globals().glob_Ownable)") {
		t.Errorf("the clause no longer reads the written global Ownable:\n%s", vpr)
	}
}

// withSpecModule writes a module declaring body and makes it resolvable for
// this test, restoring the global search path afterwards.
func withSpecModule(t *testing.T, module, body string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, module+".spec"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	old := userSpeclib
	userSpeclib = dir
	t.Cleanup(func() { userSpeclib = old })
}

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// A sibling's `// @ use` module is part of the package ghost namespace, so a
// one-file translation must not read glob_result_g() as the field of result
// (T179 F-A' through a module).
func TestSiblingModuleGhostShadowsGlobalField(t *testing.T) {
	withSpecModule(t, "mymod", "pure func glob_result_g() int { 42 }\n")
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"a.gno": "package a\n\nvar result int\n\nfunc init() { result = 5 }\n\n" +
			"// @ ensures res0 == glob_result_g()\nfunc F() (res0 int) { return result }\n",
		"b.gno": "package a\n\n// @ use \"mymod\"\n",
	})
	a := filepath.Join(dir, "a.gno")
	for _, paths := range [][]string{{a}, {a, filepath.Join(dir, "b.gno")}} {
		vpr, _, err := translatePackage(paths, false)
		if err != nil {
			t.Fatalf("%d files: %v", len(paths), err)
		}
		if ensuresLine(vpr, "res0 == globals().glob_result_g") {
			t.Errorf("%d files: the module ghost lost to the sugar:\n%s", len(paths), vpr)
		}
		if !ensuresLine(vpr, "res0 == glob_result_g_g()") {
			t.Errorf("%d files: the clause does not call the module ghost:\n%s", len(paths), vpr)
		}
	}
}

// A `*_filetest.gno` sibling is part of the package a directory translation
// sees, so its block ghost shadows the sugar in a one-file translation too.
func TestSiblingFiletestGhostShadowsGlobalField(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"a.gno": "package a\n\nvar result int\n\nfunc init() { result = 5 }\n\n" +
			"// @ ensures res0 == glob_result_g()\nfunc F() (res0 int) { return result }\n",
		"b_filetest.gno": "package main\n\n/*@\npure func glob_result_g() int { 42 }\n@*/\n\nfunc main() {}\n",
	})
	a := filepath.Join(dir, "a.gno")
	for _, paths := range [][]string{{a}, {a, filepath.Join(dir, "b_filetest.gno")}} {
		vpr, _, err := translatePackage(paths, false)
		if err != nil {
			t.Fatalf("%d files: %v", len(paths), err)
		}
		if ensuresLine(vpr, "res0 == globals().glob_result_g") {
			t.Errorf("%d files: the filetest ghost lost to the sugar:\n%s", len(paths), vpr)
		}
		if !ensuresLine(vpr, "res0 == glob_result_g_g()") {
			t.Errorf("%d files: the clause does not call the filetest ghost:\n%s", len(paths), vpr)
		}
	}
}

// A module any file uses is known before any body, so a caller in an earlier
// file names the ghost in either order (T179 F-D, module dimension).
func TestModuleGhostNameIsPackageWideAcrossFileOrder(t *testing.T) {
	withSpecModule(t, "mymod", "pure func glob_result_g() int { 42 }\n")
	caller := "package a\n\nvar result int\n\nfunc init() { result = 5 }\n\n" +
		"/*@\npure func caller() int { glob_result_g() }\n@*/\n"
	use := "package a\n\n// @ use \"mymod\"\n"
	for _, reverse := range []bool{false, true} {
		dir := t.TempDir()
		writeFiles(t, dir, map[string]string{"a.gno": caller, "z.gno": use})
		paths := []string{filepath.Join(dir, "a.gno"), filepath.Join(dir, "z.gno")}
		if reverse {
			paths = []string{paths[1], paths[0]}
		}
		vpr, _, err := translatePackage(paths, false)
		if err != nil {
			t.Fatalf("reverse=%v: %v", reverse, err)
		}
		if strings.Contains(functionBody(vpr, "caller"), "globals().glob_result_g") {
			t.Errorf("reverse=%v: caller reads the global field:\n%s", reverse, vpr)
		}
		if !strings.Contains(functionBody(vpr, "caller"), "glob_result_g_g()") {
			t.Errorf("reverse=%v: caller does not call the module ghost:\n%s", reverse, vpr)
		}
	}
}

// A module ghost whose Viper name is a real field's own name cannot be
// declared beside it: the collision is refused, never turned into a field
// read that proves a different program (T179 fix5).
func TestModuleGhostViperCollisionRefuses(t *testing.T) {
	withSpecModule(t, "othermod", "pure func glob_X() int { 42 }\n")
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"a.gno": "package a\n\nvar X int\n\nfunc init() { X = 5 }\n\n" +
			"// @ ensures res0 == glob_X()\nfunc F() (res0 int) { return X }\n",
		"b.gno": "package a\n\n// @ use \"othermod\"\n",
	})
	a := filepath.Join(dir, "a.gno")
	for _, paths := range [][]string{{a}, {a, filepath.Join(dir, "b.gno")}} {
		vpr, tr, err := translatePackage(paths, false)
		if err != nil {
			t.Fatalf("%d files: %v", len(paths), err)
		}
		errs := strings.Join(tr.refusals(), "\n")
		if !strings.Contains(errs, "collides with the field for global X") {
			t.Errorf("%d files: no collision refusal: %q", len(paths), errs)
		}
		if ensuresLine(vpr, "res0 == globals().glob_X") {
			t.Errorf("%d files: the clause silently reads the real field:\n%s", len(paths), vpr)
		}
	}
}

// A sibling file's written global is a field package-wide: a ghost in the
// file translated alone must refuse the collision, and the directory form
// must give the same answer, never one verified and one declared twice
// (T179 fix5 F2).
func TestGhostNameIsPackageWideCollisionRefusesBothForms(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"a.gno": "package a\n\n/*@\npure func glob_X() int { 42 }\n@*/\n\n" +
			"// @ ensures res0 == glob_X()\nfunc F() (res0 int) { return X }\n",
		"b.gno": "package a\n\nvar X int\n\nfunc init() { X = 5 }\n",
	})
	a, b := filepath.Join(dir, "a.gno"), filepath.Join(dir, "b.gno")
	for _, paths := range [][]string{{a}, {a, b}} {
		_, tr, err := translatePackage(paths, false)
		if err != nil {
			t.Fatalf("%d files: %v", len(paths), err)
		}
		errs := strings.Join(tr.refusals(), "\n")
		if !strings.Contains(errs, "collides with the field for global X") {
			t.Errorf("%d files: no collision refusal: %q", len(paths), errs)
		}
	}
}

// functionBody is the emitted text of one Viper function, up to the next.
func functionBody(vpr, name string) string {
	lines := strings.Split(vpr, "\n")
	for i, line := range lines {
		if !strings.HasPrefix(line, "function "+name+"(") {
			continue
		}
		var body []string
		for _, l := range lines[i+1:] {
			if strings.HasPrefix(l, "function ") || strings.HasPrefix(l, "method ") {
				break
			}
			body = append(body, l)
		}
		return strings.Join(body, "\n")
	}
	return ""
}

// ensuresLine reports whether a clause line carries the given text.
func ensuresLine(vpr, text string) bool {
	for _, line := range strings.Split(vpr, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "ensures") && strings.Contains(line, text) {
			return true
		}
	}
	return false
}

// A read-only package global reserves its Viper name too: constGlobal emits
// `function glob_X()` where a written global emits a field, so a ghost of that
// name still collides. Sibling declaration counts in the one-file form
// (T179 fix6).
func TestReadOnlyGlobalCollisionRefuses(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"a.gno": "package a\n\n// @ ensures res0 == glob_X()\nfunc F() (res0 int) { return X }\n",
		"b.gno": "package a\n\nvar X int\n\n/*@\npure func glob_X() int { 42 }\n@*/\n",
	})
	a, b := filepath.Join(dir, "a.gno"), filepath.Join(dir, "b.gno")
	for _, paths := range [][]string{{a}, {a, b}} {
		vpr, tr, err := translatePackage(paths, false)
		if err != nil {
			t.Fatalf("%d files: %v", len(paths), err)
		}
		errs := strings.Join(tr.refusals(), "\n")
		if !strings.Contains(errs, "collides with the field for global X") {
			t.Errorf("%d files: no collision refusal: %q", len(paths), errs)
		}
		if strings.Contains(errs, "declared twice") {
			t.Errorf("%d files: self-check caught it, not the collision: %q", len(paths), errs)
		}
		if ensuresLine(vpr, "globals().glob_X") || ensuresLine(vpr, "res0 := glob_X()") {
			t.Errorf("%d files: the clause silently reads the global:\n%s", len(paths), vpr)
		}
	}

	// A read-only struct global in a sibling: constGlobal renders it as a
	// Ref field, and the ghost's body still must not be dropped for it.
	sdir := t.TempDir()
	writeFiles(t, sdir, map[string]string{
		"a.gno": "package a\n\n/*@\npure func glob_X() int { 42 }\n@*/\n\n" +
			"// @ ensures res0 == glob_X()\nfunc F() (res0 int) { return 42 }\n",
		"b.gno": "package a\n\ntype T struct{ N int }\n\nvar X T\n",
	})
	a = filepath.Join(sdir, "a.gno")
	_, tr, err := translatePackage([]string{a}, false)
	if err != nil {
		t.Fatalf("struct one file: %v", err)
	}
	if errs := strings.Join(tr.refusals(), "\n"); !strings.Contains(errs, "collides with the field for global X") {
		t.Errorf("struct one file: no collision refusal: %q", errs)
	}
}

// A collision is declaration-time and package-wide: a clause that reads the
// global first (declaring the field's nullary function) and a sibling ghost no
// clause calls both refuse, one file and directory (T179 fix7).
func TestGhostCollisionIsPackageWideDeclarationTime(t *testing.T) {
	const sib = "package a\n\nvar X int\n\n/*@\npure func glob_X() int { 42 }\n@*/\n"
	cases := []struct{ name, a string }{
		{"earlyread-lateghostcall", "package a\n\n" +
			"// @ ensures res0 == X\nfunc A() (res0 int) { return X }\n\n" +
			"// @ ensures res0 == glob_X()\nfunc B() (res0 int) { return X }\n"},
		{"twin-ensures", "package a\n\n" +
			"// @ ensures res0 == X\n// @ ensures res0 == glob_X()\nfunc B() (res0 int) { return X }\n"},
		{"predicate", "package a\n\n/*@\npredicate P() { X == 0 }\n@*/\n\n" +
			"// @ ensures res0 == glob_X()\nfunc B() (res0 int) { return X }\n"},
		{"uncalled-sibghost", "package a\n\n// @ ensures res0 == 42\nfunc F() (res0 int) { return 42 }\n"},
	}
	for _, tc := range cases {
		dir := t.TempDir()
		writeFiles(t, dir, map[string]string{"a.gno": tc.a, "b.gno": sib})
		a, b := filepath.Join(dir, "a.gno"), filepath.Join(dir, "b.gno")
		for _, paths := range [][]string{{a}, {a, b}} {
			_, tr, err := translatePackage(paths, false)
			if err != nil {
				t.Fatalf("%s %d files: %v", tc.name, len(paths), err)
			}
			errs := strings.Join(tr.refusals(), "\n")
			if !strings.Contains(errs, "collides with the field for global X") {
				t.Errorf("%s %d files: no collision refusal: %q", tc.name, len(paths), errs)
			}
			if strings.Contains(errs, "declared twice") {
				t.Errorf("%s %d files: self-check caught it, not the collision: %q", tc.name, len(paths), errs)
			}
		}
	}
}

// A /*@raw sibling declares a callable in the same Viper namespace, so a
// raw name equal to a package global's field must refuse in both forms,
// with the collision message rather than the structural check (T179 fix8).
func TestRawGhostCollisionRefusesBothForms(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"a.gno": "package a\n\nvar X int\n\n// @ ensures res0 == glob_X()\nfunc F() (res0 int) { return X }\n",
		"b.gno": "package a\n\n/*@raw\nfunction glob_X(): Int { 42 }\n@*/\n",
	})
	a, b := filepath.Join(dir, "a.gno"), filepath.Join(dir, "b.gno")
	for _, paths := range [][]string{{a}, {a, b}} {
		vpr, tr, err := translatePackage(paths, false)
		if err != nil {
			t.Fatalf("%d files: %v", len(paths), err)
		}
		errs := strings.Join(tr.refusals(), "\n")
		if !strings.Contains(errs, "collides with the field for global X") {
			t.Errorf("%d files: no collision refusal: %q", len(paths), errs)
		}
		if strings.Contains(errs, "declared twice") {
			t.Errorf("%d files: self-check caught it, not the collision: %q", len(paths), errs)
		}
		if ensuresLine(vpr, "globals().glob_X") {
			t.Errorf("%d files: the clause reads the field:\n%s", len(paths), vpr)
		}
	}
}

// A raw ghost that collides with nothing keeps its verbatim body (T179 fix8).
func TestRawGhostNonCollidingStillTranslates(t *testing.T) {
	dir := t.TempDir()
	src := "package a\n\nvar Y int\n\n/*@raw\nfunction glob_X(): Int { 42 }\n@*/\n\n" +
		"// @ ensures res0 == glob_X()\nfunc F() (res0 int) { return Y }\n"
	path := filepath.Join(dir, "a.gno")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, tr, err := translatePackage([]string{path}, false)
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	if errs := strings.Join(tr.refusals(), "\n"); errs != "" {
		t.Errorf("non-colliding raw ghost refused: %q", errs)
	}
	if !strings.Contains(vpr, "function glob_X(): Int { 42 }") {
		t.Errorf("the raw body is gone:\n%s", vpr)
	}
}

// A `_filetest.gno` is its own package: its ghost must not over-refuse the
// package under test, in either form (T179 fix8 finding C).
func TestFiletestGhostDoesNotRefusePackage(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"a.gno":          "package a\n\nvar X int\n\n// @ ensures res0 == 42\nfunc F() (res0 int) { return 42 }\n",
		"z_filetest.gno": "package main\n\n/*@\npure func glob_X() int { 42 }\n@*/\n\nfunc main() {}\n",
	})
	a, z := filepath.Join(dir, "a.gno"), filepath.Join(dir, "z_filetest.gno")
	for _, paths := range [][]string{{a}, {a, z}} {
		_, tr, err := translatePackage(paths, false)
		if err != nil {
			t.Fatalf("%d files: %v", len(paths), err)
		}
		if errs := strings.Join(tr.refusals(), "\n"); strings.Contains(errs, "collides") {
			t.Errorf("%d files: filetest ghost over-refuses: %q", len(paths), errs)
		}
	}
}

// checkRawCollisionBothForms asserts both translation forms refuse with the
// collision message, not the structural duplicate check, and never read the field.
func checkRawCollisionBothForms(t *testing.T, a, b string) {
	t.Helper()
	for _, paths := range [][]string{{a}, {a, b}} {
		vpr, tr, err := translatePackage(paths, false)
		if err != nil {
			t.Fatalf("%d files: %v", len(paths), err)
		}
		errs := strings.Join(tr.refusals(), "\n")
		if !strings.Contains(errs, "collides with the field for global X") {
			t.Errorf("%d files: no collision refusal: %q", len(paths), errs)
		}
		if strings.Contains(errs, "declared twice") {
			t.Errorf("%d files: self-check caught it, not the collision: %q", len(paths), errs)
		}
		if ensuresLine(vpr, "globals().glob_X") {
			t.Errorf("%d files: the clause reads the field:\n%s", len(paths), vpr)
		}
	}
}

// A raw `method` is a top-level declaration too, so it collides with the
// global's accessor like any other Viper name (T179 fix9).
func TestRawMethodCollisionRefusesBothForms(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"a.gno": "package a\n\nvar X int\n\n// @ ensures res0 == glob_X()\nfunc F() (res0 int) { return X }\n",
		"b.gno": "package a\n\n/*@raw\nmethod glob_X() returns (res0: Int) { res0 := 42 }\n@*/\n",
	})
	checkRawCollisionBothForms(t, filepath.Join(dir, "a.gno"), filepath.Join(dir, "b.gno"))
}

// A declaration whose keyword and name sit on separate lines is still one
// top-level declaration and must be scanned as such (T179 fix9).
func TestRawMultilineCollisionRefusesBothForms(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"a.gno": "package a\n\nvar X int\n\n// @ ensures res0 == glob_X()\nfunc F() (res0 int) { return X }\n",
		"b.gno": "package a\n\n/*@raw\nfunction\nglob_X(): Int { 42 }\n@*/\n",
	})
	checkRawCollisionBothForms(t, filepath.Join(dir, "a.gno"), filepath.Join(dir, "b.gno"))
}

// A single-line /*@raw ... @*/ block is a complete block; dropping it would
// silently lose the raw body and let both forms verify (T179 fix9).
func TestRawSingleLineCollisionRefusesBothForms(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"a.gno": "package a\n\nvar X int\n\n// @ ensures res0 == glob_X()\nfunc F() (res0 int) { return X }\n",
		"b.gno": "package a\n\n/*@raw function glob_X(): Int { 42 } @*/\n",
	})
	checkRawCollisionBothForms(t, filepath.Join(dir, "a.gno"), filepath.Join(dir, "b.gno"))
}

// A name mentioned in a string or comment is not a declaration; the block
// declares msg and must translate without refusal (T179 fix9).
func TestRawStringMentionDoesNotRefuse(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"a.gno": "package a\n\nvar X int\n\n// @ ensures res0 == glob_X()\nfunc F() (res0 int) { return X }\n",
		"b.gno": "package a\n\n/*@raw\nfunction msg(): Int { 0 }\n// \"function glob_X\"\n@*/\n",
	})
	a, b := filepath.Join(dir, "a.gno"), filepath.Join(dir, "b.gno")
	for _, paths := range [][]string{{a}, {a, b}} {
		_, tr, err := translatePackage(paths, false)
		if err != nil {
			t.Fatalf("%d files: %v", len(paths), err)
		}
		if errs := strings.Join(tr.refusals(), "\n"); errs != "" {
			t.Errorf("%d files: string mention over-refuses: %q", len(paths), errs)
		}
	}
}

// A `field` indented inside an adt is not a top-level name; the block declares
// Box and must translate without refusal (T179 fix9).
func TestRawAdtFieldDoesNotRefuse(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"a.gno": "package a\n\nvar X int\n\n// @ ensures res0 == glob_X()\nfunc F() (res0 int) { return X }\n",
		"b.gno": "package a\n\n/*@raw\nadt Box {\n  field glob_X: Int\n}\n@*/\n",
	})
	a, b := filepath.Join(dir, "a.gno"), filepath.Join(dir, "b.gno")
	for _, paths := range [][]string{{a}, {a, b}} {
		_, tr, err := translatePackage(paths, false)
		if err != nil {
			t.Fatalf("%d files: %v", len(paths), err)
		}
		if errs := strings.Join(tr.refusals(), "\n"); errs != "" {
			t.Errorf("%d files: adt field over-refuses: %q", len(paths), errs)
		}
	}
}

// An ADT constructor is a top-level Viper name, so one named like a global's
// accessor must refuse both forms rather than drop the whole raw body (T317).
func TestRawAdtConstructorCollisionRefusesBothForms(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"a.gno": "package a\n\nvar X int\n\n// @ ensures res0 == glob_X()\nfunc F() (res0 int) { return X }\n",
		"b.gno": "package a\n\n/*@raw\nadt Box { glob_X() }\n@*/\n",
	})
	checkRawCollisionBothForms(t, filepath.Join(dir, "a.gno"), filepath.Join(dir, "b.gno"))
}

// A constructor with arguments is the same top-level name (T317).
func TestRawAdtConstructorArgsCollisionRefusesBothForms(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"a.gno": "package a\n\nvar X int\n\n// @ ensures res0 == glob_X()\nfunc F() (res0 int) { return X }\n",
		"b.gno": "package a\n\n/*@raw\nadt Box { glob_X(x: Int) }\n@*/\n",
	})
	checkRawCollisionBothForms(t, filepath.Join(dir, "a.gno"), filepath.Join(dir, "b.gno"))
}

// The constructor name and its `(` on separate lines are still one name (T317).
func TestRawAdtConstructorSplitCollisionRefusesBothForms(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"a.gno": "package a\n\nvar X int\n\n// @ ensures res0 == glob_X()\nfunc F() (res0 int) { return X }\n",
		"b.gno": "package a\n\n/*@raw\nadt Box { glob_X\n() }\n@*/\n",
	})
	checkRawCollisionBothForms(t, filepath.Join(dir, "a.gno"), filepath.Join(dir, "b.gno"))
}

// A generic ADT's constructor is the same top-level name; the type-parameter
// list between the name and `{` must not hide it (T317 r1).
func TestRawAdtGenericConstructorCollisionRefusesBothForms(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"a.gno": "package a\n\nvar X int\n\n// @ ensures res0 == glob_X()\nfunc F() (res0 int) { return X }\n",
		"b.gno": "package a\n\n/*@raw\nadt Box[T] { glob_X() }\n@*/\n",
	})
	checkRawCollisionBothForms(t, filepath.Join(dir, "a.gno"), filepath.Join(dir, "b.gno"))
}

// A generic ADT constructor with arguments is the same top-level name (T317 r1).
func TestRawAdtGenericConstructorArgsCollisionRefusesBothForms(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"a.gno": "package a\n\nvar X int\n\n// @ ensures res0 == glob_X()\nfunc F() (res0 int) { return X }\n",
		"b.gno": "package a\n\n/*@raw\nadt Box[T] { glob_X(x: T) }\n@*/\n",
	})
	checkRawCollisionBothForms(t, filepath.Join(dir, "a.gno"), filepath.Join(dir, "b.gno"))
}

// A raw declaration indented on its line is still a top-level Viper
// declaration: Viper's parser ignores leading whitespace (T179 fix10).
func TestRawIndentedFunctionCollisionRefusesBothForms(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"a.gno": "package a\n\nvar X int\n\n// @ ensures res0 == glob_X()\nfunc F() (res0 int) { return X }\n",
		"b.gno": "package a\n\n/*@raw\n  function glob_X(): Int { 42 }\n@*/\n",
	})
	checkRawCollisionBothForms(t, filepath.Join(dir, "a.gno"), filepath.Join(dir, "b.gno"))
}

// An indented raw `method` is a top-level declaration too (T179 fix10).
func TestRawIndentedMethodCollisionRefusesBothForms(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"a.gno": "package a\n\nvar X int\n\n// @ ensures res0 == glob_X()\nfunc F() (res0 int) { return X }\n",
		"b.gno": "package a\n\n/*@raw\n  method glob_X() returns (res0: Int) { res0 := 42 }\n@*/\n",
	})
	checkRawCollisionBothForms(t, filepath.Join(dir, "a.gno"), filepath.Join(dir, "b.gno"))
}

// A `function` nested in an indented `domain` body is a top-level
// declaration, so its name collides with a global's accessor (T179 fix10).
func TestRawDomainFunctionCollisionRefusesBothForms(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"a.gno": "package a\n\nvar X int\n\n// @ ensures res0 == glob_X()\nfunc F() (res0 int) { return X }\n",
		"b.gno": "package a\n\n/*@raw\ndomain Box {\n  function glob_X(): Int\n}\n@*/\n",
	})
	checkRawCollisionBothForms(t, filepath.Join(dir, "a.gno"), filepath.Join(dir, "b.gno"))
}

// A `//` inside a string literal must not hide a declaration after it on the
// same line; the string's text is not a declaration either (T179 fix10).
func TestRawStringLiteralDoesNotHideDeclaration(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"a.gno": "package a\n\nvar X int\n\n// @ ensures res0 == glob_X()\nfunc F() (res0 int) { return X }\n",
		"b.gno": "package a\n\n/*@raw function msg(): Int { \"a//b\" } function glob_X(): Int { 42 } @*/\n",
	})
	checkRawCollisionBothForms(t, filepath.Join(dir, "a.gno"), filepath.Join(dir, "b.gno"))
}

// A closer sharing its line with raw content still ends the block; dropping
// it loses the body and lets both forms verify (T179 fix11).
func TestRawCloserOnContentLineRefusesBothForms(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"a.gno": "package a\n\nvar X int\n\n// @ ensures res0 == glob_X()\nfunc F() (res0 int) { return X }\n",
		"b.gno": "package a\n\n/*@raw\nfunction glob_X(): Int { 42 } @*/\n",
	})
	checkRawCollisionBothForms(t, filepath.Join(dir, "a.gno"), filepath.Join(dir, "b.gno"))
}

// Raw content on the opener line, closer on the next, is a block too; skipping
// it loses the body and lets both forms verify (T179 fix11).
func TestRawContentOnOpenerLineRefusesBothForms(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"a.gno": "package a\n\nvar X int\n\n// @ ensures res0 == glob_X()\nfunc F() (res0 int) { return X }\n",
		"b.gno": "package a\n\n/*@raw function glob_X(): Int { 42 }\n@*/\n",
	})
	checkRawCollisionBothForms(t, filepath.Join(dir, "a.gno"), filepath.Join(dir, "b.gno"))
}

// In Gno the raw block's Go comment ends at the "*/" inside "@*/", so a
// trailing // comment on the closer line is ordinary source and must not
// keep the block open; dropping it loses the body (T316 fix11 r12).
func TestRawCloserThenTrailingCommentRefusesBothForms(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"a.gno": "package a\n\nvar X int\n\n// @ ensures res0 == glob_X()\nfunc F() (res0 int) { return X }\n",
		"b.gno": "package a\n\n/*@raw\nfunction glob_X(): Int { 42 }\n@*/ // note\n",
	})
	checkRawCollisionBothForms(t, filepath.Join(dir, "a.gno"), filepath.Join(dir, "b.gno"))
}

// The same holds when the closer shares a line with content and a trailing
// block comment follows it (T316 fix11 r12).
func TestRawCloserThenTrailingBlockCommentRefusesBothForms(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"a.gno": "package a\n\nvar X int\n\n// @ ensures res0 == glob_X()\nfunc F() (res0 int) { return X }\n",
		"b.gno": "package a\n\n/*@raw\nfunction glob_X(): Int { 42 } @*/ /* trailing */\n",
	})
	checkRawCollisionBothForms(t, filepath.Join(dir, "a.gno"), filepath.Join(dir, "b.gno"))
}

// A single-line block whose closer is followed by a comment is still complete
// for the same reason (T316 fix11 r12).
func TestRawSingleLineThenTrailingCommentRefusesBothForms(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"a.gno": "package a\n\nvar X int\n\n// @ ensures res0 == glob_X()\nfunc F() (res0 int) { return X }\n",
		"b.gno": "package a\n\n/*@raw function glob_X(): Int { 42 } @*/ // note\n",
	})
	checkRawCollisionBothForms(t, filepath.Join(dir, "a.gno"), filepath.Join(dir, "b.gno"))
}

// A bare "*/" ends a raw block's Go comment; a later "@*/" inside real source
// is not the closer and must not be absorbed into the raw body (T316 r3 F-A).
func TestRawBareCloserThenStringDoesNotCollide(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"a.gno": "package a\n\nvar X int\n\n// @ ensures res0 == glob_X()\nfunc F() (res0 int) { return X }\n",
		"b.gno": "package a\n\n/*@raw\nfunction msg(): Int { 0 }\n*/ var s = `function glob_X(): Int { 42 }\n@*/`\n",
	})
	a, b := filepath.Join(dir, "a.gno"), filepath.Join(dir, "b.gno")
	for _, paths := range [][]string{{a}, {a, b}} {
		vpr, tr, err := translatePackage(paths, false)
		if err != nil {
			t.Fatalf("%d files: %v", len(paths), err)
		}
		if errs := strings.Join(tr.refusals(), "\n"); errs != "" {
			t.Errorf("%d files: phantom collision refused: %q", len(paths), errs)
		}
		if len(paths) == 2 && !strings.Contains(vpr, "function msg(): Int { 0 }") {
			t.Errorf("%d files: the raw body is wrong:\n%s", len(paths), vpr)
		}
	}
}

// The same bare "*/" end must not absorb a later quoted "@*/" into the raw
// body, which the backend cannot parse (T316 r3 F-B).
func TestRawBareCloserThenQuotedAtTranslatesBothForms(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"a.gno": "package a\n\nvar X int\n\n// @ ensures res0 == glob_X()\nfunc F() (res0 int) { return X }\n",
		"b.gno": "package a\n\n/*@raw\nfunction msg(): Int { 0 }\n*/\nvar s = \"@*/\"\n",
	})
	a, b := filepath.Join(dir, "a.gno"), filepath.Join(dir, "b.gno")
	for _, paths := range [][]string{{a}, {a, b}} {
		vpr, tr, err := translatePackage(paths, false)
		if err != nil {
			t.Fatalf("%d files: %v", len(paths), err)
		}
		if errs := strings.Join(tr.refusals(), "\n"); errs != "" {
			t.Errorf("%d files: refused: %q", len(paths), errs)
		}
		if len(paths) == 2 {
			if !strings.Contains(vpr, "function msg(): Int { 0 }") {
				t.Errorf("%d files: the raw body is wrong:\n%s", len(paths), vpr)
			}
			if strings.Contains(vpr, "*/\nvar s =") {
				t.Errorf("%d files: source absorbed into raw Viper:\n%s", len(paths), vpr)
			}
		}
	}
}

// A raw block closed by a bare "*/" still declares its names, so a colliding
// name refuses instead of being dropped at EOF (T316 r3).
func TestRawBareCloserCollisionRefusesBothForms(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"a.gno": "package a\n\nvar X int\n\n// @ ensures res0 == glob_X()\nfunc F() (res0 int) { return X }\n",
		"b.gno": "package a\n\n/*@raw\nfunction glob_X(): Int { 42 }\n*/\n",
	})
	checkRawCollisionBothForms(t, filepath.Join(dir, "a.gno"), filepath.Join(dir, "b.gno"))
}

// A non-raw block's body is passed through verbatim, so a Viper `function`
// declaration in it is a real name and must collide like a raw one (T318).
func TestRawNonRawFunctionCollisionRefusesBothForms(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"a.gno": "package a\n\nvar X int\n\n// @ ensures res0 == glob_X()\nfunc F() (res0 int) { return X }\n",
		"b.gno": "package a\n\n/*@ function glob_X(): Int { 42 }\n@*/\n",
	})
	checkRawCollisionBothForms(t, filepath.Join(dir, "a.gno"), filepath.Join(dir, "b.gno"))
}

// `/*@ raw` is not the documented spelling, but its body is passed through
// verbatim, so it must refuse rather than let the one-file form verify (T318).
func TestRawSpaceOpenerDoesNotVerify(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"a.gno": "package a\n\nvar X int\n\n// @ ensures res0 == glob_X()\nfunc F() (res0 int) { return X }\n",
		"b.gno": "package a\n\n/*@ raw function glob_X(): Int { 42 }\n@*/\n",
	})
	checkRawCollisionBothForms(t, filepath.Join(dir, "a.gno"), filepath.Join(dir, "b.gno"))
}

// A /*@ block after code on the same line is a Go block comment too; its
// names must not be silently dropped and let the one-file form verify (T318).
func TestRawInlineAfterCodeDoesNotVerify(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"a.gno": "package a\n\nvar X int\n\n// @ ensures res0 == glob_X()\nfunc F() (res0 int) { return X }\n",
		"b.gno": "package a\n\nvar Z int /*@raw function glob_X(): Int { 42 } @*/\n",
	})
	checkRawCollisionBothForms(t, filepath.Join(dir, "a.gno"), filepath.Join(dir, "b.gno"))
}

// An inline /*@ after code is one Go comment ending at the next @*/; a
// later line-start /*@raw is body text to Gno but a fresh block to the
// translation, so both passes must agree and refuse (T318 r1 F1).
func TestRawInlineOpenerSwallowingLaterBlockRefusesBothForms(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"a.gno": "package a\n\nvar X int\n\n// @ ensures res0 == glob_X()\nfunc F() (res0 int) { return X }\n",
		"b.gno": "package a\n\nvar Z int /*@ predicate P() { true }\n/*@raw function glob_X(): Int { 42 } @*/\n",
	})
	a, b := filepath.Join(dir, "a.gno"), filepath.Join(dir, "b.gno")
	for _, paths := range [][]string{{a}, {a, b}} {
		vpr, tr, err := translatePackage(paths, false)
		if err != nil {
			t.Fatalf("%d files: %v", len(paths), err)
		}
		if errs := strings.Join(tr.refusals(), "\n"); errs == "" {
			t.Errorf("%d files: no refusal", len(paths))
		}
		if ensuresLine(vpr, "globals().glob_X") {
			t.Errorf("%d files: the clause reads the field:\n%s", len(paths), vpr)
		}
	}
}

// A verbatim Viper declaration after a recognised head in the same non-raw
// block is still emitted, so its name collides like the raw spelling
// (T318 r1 F2).
func TestRawVerbatimAfterRecognisedHeadRefusesBothForms(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"a.gno": "package a\n\nvar X int\n\n// @ ensures res0 == glob_X()\nfunc F() (res0 int) { return X }\n",
		"b.gno": "package a\n\n/*@\ncontract C(n int) bool\nfunction glob_X(): Int { 42 }\n@*/\n",
	})
	checkRawCollisionBothForms(t, filepath.Join(dir, "a.gno"), filepath.Join(dir, "b.gno"))
}

// The fresh-block reset is for inline openers only. A line-start block with
// a nested /*@raw line is one block to the translation, so the name pass must
// mirror it and still see the ghost head's name (T318 r2).
func TestRawLineStartBlockNestedRawOpenerRefusesBothForms(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"a.gno": "package a\n\nvar X int\n\n// @ ensures res0 == glob_X()\nfunc F() (res0 int) { return X }\n",
		"b.gno": "package a\n\n/*@\n/*@raw\npure func glob_X() int { 42 }\n@*/\n",
	})
	checkRawCollisionBothForms(t, filepath.Join(dir, "a.gno"), filepath.Join(dir, "b.gno"))
}

// A line-start block whose recognised head sits before a nested /*@raw line
// is one block to the translation; the name pass must collect that head too
// (T318 r2, witness a4).
func TestRawLineStartRecognisedHeadNestedRawOpenerRefusesBothForms(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"a.gno": "package a\n\nvar P int\n\n// @ ensures res0 == glob_P()\nfunc F() (res0 int) { return P }\n",
		"b.gno": "package a\n\n/*@\npure func glob_P() int { 42 }\n/*@raw function glob_X(): Int { 42 }\n@*/\n",
	})
	a, b := filepath.Join(dir, "a.gno"), filepath.Join(dir, "b.gno")
	for _, paths := range [][]string{{a}, {a, b}} {
		vpr, tr, err := translatePackage(paths, false)
		if err != nil {
			t.Fatalf("%d files: %v", len(paths), err)
		}
		errs := strings.Join(tr.refusals(), "\n")
		if !strings.Contains(errs, "collides with the field for global P") {
			t.Errorf("%d files: no collision refusal: %q", len(paths), errs)
		}
		if strings.Contains(errs, "declared twice") {
			t.Errorf("%d files: self-check caught it, not the collision: %q", len(paths), errs)
		}
		if ensuresLine(vpr, "globals().glob_P") {
			t.Errorf("%d files: the clause reads the field:\n%s", len(paths), vpr)
		}
	}
}
