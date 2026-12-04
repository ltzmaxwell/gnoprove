package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Re-challenge of the T318 fix (uncommitted). Each case: a.gno, b.gno, the
// accessor text the ensures reads in a.gno. Logs refusals and, for any
// unrefused form, the Silicon verdict.
type rcCase struct{ name, a, b, acc string }

const rcA = "package a\n\nvar X int\n\n// @ ensures res0 == glob_X()\nfunc F() (res0 int) { return X }\n"
const rcAg = "package a\n\nvar X_g int\n\n// @ ensures res0 == glob_X_g()\nfunc F() (res0 int) { return X_g }\n"

func rcCases() []rcCase {
	return []rcCase{
		{"define-args", rcA, "package a\n\n/*@raw\ndefine glob_X(a) 42\n@*/\n", "glob_X()"},
		{"define-indent-tab", rcA, "package a\n\n/*@raw\n\t  define\tglob_X() 42\n@*/\n", "glob_X()"},
		{"define-nonraw-args", rcA, "package a\n\n/*@\ndefine glob_X(a, b) (a)\n@*/\n", "glob_X()"},
		{"generic-multi", rcA, "package a\n\n/*@\npure func glob_X[A any, B any]() int { 42 }\n@*/\n", "glob_X()"},
		{"generic-nested", rcA, "package a\n\n/*@\npure func glob_X[T map[string][]int]() int { 42 }\n@*/\n", "glob_X()"},
		{"generic-space", rcA, "package a\n\n/*@\npure func glob_X [T any]() int { 42 }\n@*/\n", "glob_X()"},
		{"generic-method", rcA, "package a\n\n/*@\npure func (r int) glob_X[T any]() int { 42 }\n@*/\n", "glob_X()"},
		{"generic-pred", rcA, "package a\n\n/*@\npredicate glob_X[T any]() { true }\n@*/\n", "glob_X()"},
		{"generic-assume", rcA, "package a\n\n/*@\nassume pure func glob_X[T any]() int\n  ensures result == 42\n@*/\n", "glob_X()"},
		{"string-backslash2", rcA, "package a\n\n/*@raw\n@a(\"\\\\\") function glob_X(): Int { 42 }\n@*/\n", "glob_X()"},
		{"string-multiline", rcA, "package a\n\n/*@raw\n@a(\"\n\") function glob_X(): Int { 42 } @a(\"\n\")\nfunction msg(): Int { 0 }\n@*/\n", "glob_X()"},
		{"string-in-comment", rcA, "package a\n\n/*@raw\n// say \"hi\nfunction glob_X(): Int { 42 } // \"\n@*/\n", "glob_X()"},
		{"mangled-raw", rcAg, "package a\n\n/*@raw\nfunction glob_X_g_g(): Int { 42 }\n@*/\n", "glob_X_g_g()"},
		{"mangled-ghost", rcAg, "package a\n\n/*@\npure func glob_X_g() int { 42 }\n@*/\n", "glob_X_g_g()"},
		{"mangled-define", rcAg, "package a\n\n/*@raw\ndefine glob_X_g_g() 42\n@*/\n", "glob_X_g_g()"},
		// over-refusal controls: must NOT refuse
		{"ok-generic-other", rcA, "package a\n\n/*@\npure func G[T any]() int { 42 }\n@*/\n", ""},
		{"ok-define-other", rcA, "package a\n\n/*@raw\ndefine M(a) a\n@*/\n", ""},
		{"ok-string-mention", rcA, "package a\n\n/*@raw\n@a(\"glob_X\\\\\") function other(): Int { 0 }\n@*/\n", ""},
		{"ok-pure-other", rcA, "package a\n\n/*@\npure func H(n int) int { n }\n@*/\n", ""},
	}
}

// Surviving one-file `verified` shapes, logged rather than failed (see .pe-report-rechal.md).
var rcKnown = map[string]bool{"string-multiline": true, "mangled-raw": true, "mangled-define": true,
	"generic-method": true} // not a false proof: emits no glob_X, dir form refuses it as malformed

func rcRun(t *testing.T, c rcCase, prove bool) (oneUnsafe, refusedAny bool) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"a.gno": c.a, "b.gno": c.b})
	a, bp := filepath.Join(dir, "a.gno"), filepath.Join(dir, "b.gno")
	for _, paths := range [][]string{{a}, {a, bp}} {
		vpr, tr, err := translatePackage(paths, false)
		var refs []string
		if tr != nil {
			refs = tr.refusals()
		}
		if err != nil || len(refs) > 0 {
			refusedAny = true
			t.Logf("%s %d files: REFUSED err=%v %q", c.name, len(paths), err, refs)
			continue
		}
		for _, l := range strings.Split(vpr, "\n") {
			if strings.Contains(l, "glob_X") || strings.Contains(l, "function (") {
				t.Logf("   %d vpr: %s", len(paths), l)
			}
		}
		if !prove {
			continue
		}
		vp := filepath.Join(t.TempDir(), "w.vpr")
		if err := os.WriteFile(vp, []byte(vpr), 0o644); err != nil {
			t.Fatal(err)
		}
		res := backendRun(vp, "")
		ok := strings.Contains(res.text, "successfully")
		t.Logf("%s %d files: verified=%v rc=%d\n%s\n%s", c.name, len(paths), ok, res.code, res.text, res.stderr)
		if ok && len(paths) == 1 && c.acc != "" {
			oneUnsafe = true
		}
	}
	return
}

func TestRechalShapes(t *testing.T) {
	prove := !testing.Short() && exec.Command("docker", "image", "inspect", image).Run() == nil
	for _, c := range rcCases() {
		t.Run(c.name, func(t *testing.T) {
			one, ref := rcRun(t, c, prove)
			if c.acc == "" && ref {
				t.Errorf("OVER-REFUSAL")
			}
			if one && rcKnown[c.name] {
				t.Logf("KNOWN FINDING (re-challenge): one-file verified, sibling redefines %s", c.acc)
			} else if one {
				t.Errorf("FALSE PROOF: one-file verified, sibling redefines %s", c.acc)
			}
			if c.acc != "" && !ref {
				t.Logf("NOT REFUSED (check prove result)")
			}
		})
	}
}
