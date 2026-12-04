package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Re-exam witnesses for T316/T317/T318 (uncommitted). Each logs, per form,
// whether it refused and whether the clause reads the accessor field.
func reexamProbe(t *testing.T, b string) (oneFileUnsafe, dirUnsafe bool) {
	t.Helper()
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"a.gno": "package a\n\nvar X int\n\n// @ ensures res0 == glob_X()\nfunc F() (res0 int) { return X }\n",
		"b.gno": b,
	})
	a, bp := filepath.Join(dir, "a.gno"), filepath.Join(dir, "b.gno")
	for _, paths := range [][]string{{a}, {a, bp}} {
		vpr, tr, err := translatePackage(paths, false)
		if err != nil {
			t.Logf("%d files: translate error: %v", len(paths), err)
			continue
		}
		errs := strings.Join(tr.refusals(), "\n")
		reads := ensuresLine(vpr, "glob_X()") // X is read-only: its accessor is function glob_X()
		t.Logf("%d files: refusals=%q readsField=%v", len(paths), errs, reads)
		if len(paths) == 2 {
			for _, l := range strings.Split(vpr, "\n") {
				if strings.Contains(l, "glob_X") {
					t.Logf("   vpr: %s", l)
				}
			}
		}
		unsafe := errs == "" && reads
		if len(paths) == 1 {
			oneFileUnsafe = unsafe
		} else {
			dirUnsafe = unsafe
		}
	}
	return
}

// TestReexamProve runs Silicon over the unrefused shapes, both forms.
func TestReexamProve(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping live Docker Silicon test in -short mode")
	}
	if exec.Command("docker", "image", "inspect", image).Run() != nil {
		t.Skip("no docker image")
	}
	cases := []struct{ name, b string }{
		{"define-raw", "package a\n\n/*@raw\ndefine glob_X() 42\n@*/\n"},
		{"escape-string", "package a\n\n/*@raw\n@a(\"\\\") function glob_X(): Int { 42 } @a(\"\\\")\nfunction msg(): Int { 0 }\n@*/\n"},
		{"generic-ghost", "package a\n\n/*@\npure func glob_X[T any]() int { 42 }\n@*/\n"},
	}
	for _, c := range cases {
		dir := t.TempDir()
		writeFiles(t, dir, map[string]string{
			"a.gno": "package a\n\nvar X int\n\n// @ ensures res0 == glob_X()\nfunc F() (res0 int) { return X }\n",
			"b.gno": c.b,
		})
		a, bp := filepath.Join(dir, "a.gno"), filepath.Join(dir, "b.gno")
		for _, paths := range [][]string{{a}, {a, bp}} {
			vpr, tr, err := translatePackage(paths, false)
			if err != nil || len(tr.refusals()) > 0 {
				t.Logf("%s %d files: refused/err %v %q", c.name, len(paths), err, tr.refusals())
				continue
			}
			vp := filepath.Join(t.TempDir(), "w.vpr")
			if err := os.WriteFile(vp, []byte(vpr), 0o644); err != nil {
				t.Fatal(err)
			}
			res := backendRun(vp, "")
			ok := strings.Contains(res.text, "successfully")
			t.Logf("%s %d files: verified=%v rc=%d\n%s\n%s", c.name, len(paths), ok, res.code, res.text, res.stderr)
		}
	}
}

func TestReexamShapes(t *testing.T) {
	cases := map[string]string{
		// required repros
		"T316-closer-on-content": "package a\n\n/*@raw\nfunction glob_X(): Int { 42 } @*/\n",
		"T316-content-on-opener": "package a\n\n/*@raw function glob_X(): Int { 42 }\n@*/\n",
		"T316-bare-closer":       "package a\n\n/*@raw\nfunction glob_X(): Int { 42 }\n*/\n",
		"T316-malformed":         "package a\n\n/*@raw\nfunction glob_X(): Int { 42 \n@*/\n",
		"T317-ctor":              "package a\n\n/*@raw\nadt Box { glob_X() }\n@*/\n",
		"T317-ctor-args":         "package a\n\n/*@raw\nadt Box { glob_X(x: Int) }\n@*/\n",
		"T317-generic":           "package a\n\n/*@raw\nadt Box[T] { glob_X() }\n@*/\n",
		"T317-generic-args":      "package a\n\n/*@raw\nadt Box[T] { glob_X(x: T) }\n@*/\n",
		"T318-nonraw":            "package a\n\n/*@ function glob_X(): Int { 42 }\n@*/\n",
		"T318-space-opener":      "package a\n\n/*@ raw function glob_X(): Int { 42 }\n@*/\n",
		"T318-inline":            "package a\n\nvar Z int /*@raw function glob_X(): Int { 42 } @*/\n",
		"T318-F1":                "package a\n\nvar Z int /*@ predicate P() { true }\n/*@raw function glob_X(): Int { 42 } @*/\n",
		"T318-F2":                "package a\n\n/*@\ncontract C(n int) bool\nfunction glob_X(): Int { 42 }\n@*/\n",
		"T318-a8":                "package a\n\n/*@\n/*@raw\npure func glob_X() int { 42 }\n@*/\n",
		// new shapes
		"N-define-raw":        "package a\n\n/*@raw\ndefine glob_X() 42\n@*/\n",
		"N-define-nonraw":     "package a\n\n/*@\ndefine glob_X() (42)\n@*/\n",
		"N-define-single":     "package a\n\n/*@raw define glob_X() 42 @*/\n",
		"N-escape-string":     "package a\n\n/*@raw\n@a(\"\\\") function glob_X(): Int { 42 } @a(\"\\\")\nfunction msg(): Int { 0 }\n@*/\n",
		"N-generic-ghost":     "package a\n\n/*@\npure func glob_X[T any]() int { 42 }\n@*/\n",
		"N-crlf":              "package a\r\n\r\n/*@raw\r\nfunction glob_X(): Int { 42 }\r\n@*/\r\n",
		"N-two-blocks":        "package a\n\n/*@raw\nfunction m(): Int { 0 }\n@*/\n\n/*@raw\nfunction glob_X(): Int { 42 }\n@*/\n",
		"N-indented-opener":   "package a\n\n\t/*@raw\n\t\tfunction glob_X(): Int { 42 }\n\t@*/\n",
		"N-tab-keyword":       "package a\n\n/*@raw\nfunction\tglob_X(): Int { 42 }\n@*/\n",
		"N-comment-split":     "package a\n\n/*@raw\nfunction // c\nglob_X(): Int { 42 }\n@*/\n",
		"N-annot-func":        "package a\n\n/*@raw\n@opaque() function glob_X(): Int { 42 }\n@*/\n",
		"N-unique-domain":     "package a\n\n/*@raw\ndomain D {\n  unique function glob_X(): Int\n}\n@*/\n",
		"N-adt-then-func":     "package a\n\n/*@raw\nadt Box { Mk() }\nfunction glob_X(): Int { 42 }\n@*/\n",
		"N-nonraw-pred-trail": "package a\n\n/*@\npredicate P() { true }\nfunction glob_X(): Int { 42 }\n@*/\n",
	}
	knownGap := map[string]bool{} // U1-U3 fixed: every shape must now refuse
	for name, b := range cases {
		t.Run(name, func(t *testing.T) {
			one, dir := reexamProbe(t, b)
			if one || dir {
				if knownGap[name] {
					t.Logf("KNOWN GAP (re-exam finding): oneFile=%v dir=%v", one, dir)
					return
				}
				t.Errorf("UNSAFE: oneFile=%v dir=%v (no refusal, clause reads accessor)", one, dir)
			}
		})
	}
}
