package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func extractVprMethod(t *testing.T, vpr, name string) string {
	t.Helper()
	marker := "method " + name + "("
	idx := strings.Index(vpr, marker)
	if idx < 0 {
		t.Fatalf("method %s not found in Viper output", name)
	}
	rest := vpr[idx:]
	depth := 0
	started := false
	for i := 0; i < len(rest); i++ {
		switch rest[i] {
		case '{':
			depth++
			started = true
		case '}':
			depth--
			if started && depth == 0 {
				return rest[:i+1]
			}
		}
	}
	return rest
}

func runTempRealms(t *testing.T, files map[string]string, target string) (string, *translator) {
	t.Helper()
	vpr, tr, err := tryTempRealms(t, files, target)
	if err != nil {
		t.Fatalf("translatePackage(%s): %v", target, err)
	}
	return vpr, tr
}

func tryTempRealms(t *testing.T, files map[string]string, target string) (string, *translator, error) {
	t.Helper()
	dir := t.TempDir()
	for name, src := range files {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		realmFiles = map[string]string{}
		realmFileSet = map[string]bool{}
		realmPrevFacts = map[string]map[string][]string{}
	})
	if _, err := loadRealms(dir); err != nil {
		t.Fatalf("loadRealms: %v", err)
	}
	return translatePackage([]string{filepath.Join(dir, target)}, false)
}

// TestBlindR11RealmsCallSiteBypasses covers all call-site shapes for
// checkCurCall, checkFrozen, and launderCall (defer, multi-value assign,
// multi-value return, method expressions, multi-arg forwarding).
func TestBlindR11RealmsCallSiteBypasses(t *testing.T) {
	baseFiles := map[string]string{
		"p.gno": `// PKGPATH: gno.land/p/r11/plib
package plib

var frozen int = 1

type Box struct {
	V int
}

func MutateFrozenVoid() {
	frozen = 2
}

func MutateFrozenTwo() (int, int) {
	frozen = 2
	return 1, 2
}

// @ requires owns(b.V)
// @ ensures  owns(b.V)
func (b *Box) Set(v int) {
	b.V = v
}

// @ requires owns(b.V)
// @ ensures  owns(b.V)
func WriteBox(b *Box, v int) {
	b.V = v
}
`,
		"other.gno": `// PKGPATH: gno.land/r/r11/other
package other

import "gno.land/p/r11/plib"

var B = &plib.Box{V: 1}

type S struct{}

func (s *S) CrossMethod(cur realm) {}

func CrossVoid(cur realm) {}

func CrossTwo(cur realm) (int, int) {
	return 1, 2
}
`,
	}

	t.Run("curCall_and_frozen_all_call_shapes", func(t *testing.T) {
		files := map[string]string{
			"p.gno":     baseFiles["p.gno"],
			"other.gno": baseFiles["other.gno"],
			"caller.gno": `// PKGPATH: gno.land/r/r11/caller
package caller

import (
	"gno.land/p/r11/plib"
	"gno.land/r/r11/other"
)

func getCur(cur realm) (realm, int) { return cur, 1 }
func consumeTwo(a, b int)           {}

func CurDefer(cur realm)           { defer other.CrossVoid(cur) }
func CurMulti(cur realm) int       { a, _ := other.CrossTwo(cur); return a }
func CurMultiRet(cur realm) (int, int) { return other.CrossTwo(cur) }
func CurMethodExpr(cur realm, s *other.S) { (*other.S).CrossMethod(s, cur) }
func CurInnerMultiArg(cur realm)   { consumeTwo(other.CrossTwo(cur)) }
func FrozenDefer()                 { defer plib.MutateFrozenVoid() }
func FrozenMulti() int             { a, _ := plib.MutateFrozenTwo(); return a }
func FrozenMultiRet() (int, int)   { return plib.MutateFrozenTwo() }
func FrozenInnerMultiArg()         { consumeTwo(plib.MutateFrozenTwo()) }
`,
		}
		_, tr := runTempRealms(t, files, "caller.gno")
		joined := strings.Join(tr.errs, "\n")
		wants := []string{
			"12: unsupported: cannot cur-call other.CrossVoid",
			"13: unsupported: cannot cur-call other.CrossTwo",
			"14: unsupported: cannot cur-call other.CrossTwo",
			"15: unsupported: cannot cur-call *other.S.CrossMethod",
			"16: unsupported: cannot cur-call other.CrossTwo",
			"17: unsupported: plib.MutateFrozenVoid writes the frozen state",
			"18: unsupported: plib.MutateFrozenTwo writes the frozen state",
			"19: unsupported: plib.MutateFrozenTwo writes the frozen state",
			"20: unsupported: plib.MutateFrozenTwo writes the frozen state",
		}
		for _, w := range wants {
			if !strings.Contains(joined, w) {
				t.Errorf("missing refusal %q in:\n%s", w, joined)
			}
		}
	})

	t.Run("launder_methodExpr_and_multiArg", func(t *testing.T) {
		files := map[string]string{
			"p.gno":     baseFiles["p.gno"],
			"other.gno": baseFiles["other.gno"],
			"caller.gno": `// PKGPATH: gno.land/r/r11/caller
package caller

import (
	"gno.land/p/r11/plib"
	"gno.land/r/r11/other"
)

func pairBox() (*plib.Box, int) {
	return other.B, 99
}

func LaunderMethodExpr(cur realm) {
	(*plib.Box).Set(other.B, 99)
}

func LaunderMultiArg(cur realm) {
	plib.WriteBox(pairBox())
}
`,
		}
		vpr, tr := runTempRealms(t, files, "caller.gno")
		if len(tr.errs) > 0 {
			t.Fatalf("unexpected translation errors: %v", tr.errs)
		}
		if faults := selfCheck(vpr); len(faults) > 0 {
			t.Fatalf("selfCheck faults: %v", faults)
		}
		for _, fn := range []string{"LaunderMethodExpr", "LaunderMultiArg"} {
			body := extractVprMethod(t, vpr, fn)
			if !strings.Contains(body, "assert rlm(") {
				t.Errorf("%s missing write-laundering stamp assert:\n%s", fn, body)
			}
		}
	})
}

// TestBlindR11RealmsPAnalysisBypasses covers /p/ AST analysis for frozen writes
// and write laundering: closures, helper methods, method name collisions,
// struct values carrying pointers, named-return closures, and multi-arg aliases.
func TestBlindR11RealmsPAnalysisBypasses(t *testing.T) {
	pSrc := `// PKGPATH: gno.land/p/r11/plib2
package plib2

var frozen int = 1

type ReadOnly struct{}

func (r *ReadOnly) Touch() {}

type Box struct {
	V int
}

var GlobalBox = &Box{V: 1}
var GlobalValBox = Box{V: 1}

// @ requires owns(b.V)
// @ ensures  owns(b.V)
func (b *Box) setV(v int) {
	b.V = v
}

// @ requires owns(b.V)
// @ ensures  owns(b.V)
func (b *Box) MutateViaHelper() {
	b.setV(99)
}

// @ requires owns(b.V)
// @ ensures  owns(b.V)
func (b *Box) Touch() {
	b.V = 99
}

func MutateFrozenViaClosure() {
	fn := func() {
		frozen = 2
	}
	fn()
}

func MutateFrozenViaGlobalMethod() {
	GlobalBox.MutateViaHelper()
}

func TriggerLaunderViaClosure(b *Box) {
	fn := func() {
		b.V = 99
	}
	fn()
}

// @ requires owns(b.V)
// @ ensures  owns(b.V)
func TriggerLaunderViaMethodCollision(b *Box) {
	b.Touch()
}

func helperSecondParam(r, w *Box) {
	w.V = 99
}

func TriggerLaunderSecondParam(b *Box) {
	helperSecondParam(b, b)
}

type Holder struct {
	B *Box
}

// @ requires h.B != nil && owns(h.B.V)
// @ ensures  owns(h.B.V)
func WriteViaStructVal(h Holder) {
	h.B.V = 99
}

func WriteViaArrVal(a [1]*Box) {
	a[0].V = 99
}

func MakeWriterNamedRet(b *Box) (fn func()) {
	fn = func() {
		b.V = 99
	}
	return
}

func makeHelper(b *Box) func() {
	return func() {
		b.V = 99
	}
}

func MakeWriterViaHelper(b *Box) func() {
	return makeHelper(b)
}
`
	otherSrc := `// PKGPATH: gno.land/r/r11/other2
package other2

import "gno.land/p/r11/plib2"

var B = &plib2.Box{V: 1}
`

	t.Run("frozen_closure_and_recv_helpers", func(t *testing.T) {
		files := map[string]string{
			"p.gno":     pSrc,
			"other.gno": otherSrc,
			"caller.gno": `// PKGPATH: gno.land/r/r11/caller2
package caller2

import "gno.land/p/r11/plib2"

func FrozenClosure()       { plib2.MutateFrozenViaClosure() }
func FrozenRecvHelper()    { plib2.GlobalBox.MutateViaHelper() }
func FrozenMethodExpr()    { (*plib2.Box).MutateViaHelper(plib2.GlobalBox) }
func FrozenValGlobal()     { plib2.GlobalValBox.MutateViaHelper() }
func FrozenGlobalCall()    { plib2.MutateFrozenViaGlobalMethod() }
`,
		}
		_, tr := runTempRealms(t, files, "caller.gno")
		joined := strings.Join(tr.errs, "\n")
		for _, want := range []string{
			"6: unsupported: plib2.MutateFrozenViaClosure writes the frozen state",
			"7: unsupported: plib2.GlobalBox.MutateViaHelper writes the frozen state",
			"8: unsupported: *plib2.Box.MutateViaHelper writes the frozen state",
			"9: unsupported: plib2.GlobalValBox.MutateViaHelper writes the frozen state",
			"10: unsupported: plib2.MutateFrozenViaGlobalMethod writes the frozen state",
		} {
			if !strings.Contains(joined, want) {
				t.Errorf("missing frozen refusal %q in:\n%s", want, joined)
			}
		}
	})

	t.Run("launder_closure_collision_struct_array_namedret_cache", func(t *testing.T) {
		files := map[string]string{
			"p.gno":     pSrc,
			"other.gno": otherSrc,
			"caller.gno": `// PKGPATH: gno.land/r/r11/caller2
package caller2

import (
	"gno.land/p/r11/plib2"
	"gno.land/r/r11/other2"
)

func LaunderClosure(cur realm) {
	plib2.TriggerLaunderViaClosure(other2.B)
}

func LaunderMethodCollision(cur realm) {
	plib2.TriggerLaunderViaMethodCollision(other2.B)
}

func LaunderCacheKeyCollision(cur realm) {
	var ro plib2.ReadOnly
	ro.Touch()
	(*plib2.Box).Touch(other2.B)
}

func LaunderSecondParam(cur realm) {
	plib2.TriggerLaunderSecondParam(other2.B)
}

func LaunderStructVal(cur realm) {
	plib2.WriteViaStructVal(plib2.Holder{B: other2.B})
}

func LaunderStructLocal(cur realm) {
	h := plib2.Holder{B: other2.B}
	plib2.WriteViaStructVal(h)
}

func LaunderArrVal(cur realm) {
	plib2.WriteViaArrVal([1]*plib2.Box{other2.B})
}
`,
			// What keeps the object: beside these, a later write of a Box is refused.
			"keeper.gno": `// PKGPATH: gno.land/r/r11/keeper2
package keeper2

import (
	"gno.land/p/r11/plib2"
	"gno.land/r/r11/other2"
)

func LaunderNamedRetClosure(cur realm) func() {
	return plib2.MakeWriterNamedRet(other2.B)
}

func LaunderHelperClosure(cur realm) func() {
	return plib2.MakeWriterViaHelper(other2.B)
}
`,
		}
		vpr, tr := runTempRealms(t, files, "caller.gno")
		kept, keeps := runTempRealms(t, files, "keeper.gno")
		if errs := append(tr.errs, keeps.errs...); len(errs) > 0 {
			t.Fatalf("unexpected translation errors: %v", errs)
		}
		if faults := append(selfCheck(vpr), selfCheck(kept)...); len(faults) > 0 {
			t.Fatalf("selfCheck faults: %v", faults)
		}
		vpr += kept
		for _, fn := range []string{
			"LaunderClosure",
			"LaunderCacheKeyCollision",
			"LaunderSecondParam",
			"LaunderStructVal",
			"LaunderStructLocal",
			"LaunderArrVal",
			"LaunderNamedRetClosure",
			"LaunderHelperClosure",
		} {
			body := extractVprMethod(t, vpr, fn)
			if !strings.Contains(body, "rlm(") {
				t.Errorf("%s missing rlm write-laundering assert:\n%s", fn, body)
			}
		}
		// b.Touch() runs as the owner of b, so the VM lets it write.
		if body := extractVprMethod(t, vpr, "LaunderMethodCollision"); strings.Contains(body, "write check:") {
			t.Errorf("LaunderMethodCollision has a write check:\n%s", body)
		}
		joinedW := strings.Join(keeps.launderWrites, "\n")
		if !strings.Contains(joinedW, "plib2.MakeWriterNamedRet returns a closure: other2.B") {
			t.Errorf("expected MakeWriterNamedRet closure diagnostic, got:\n%s", joinedW)
		}
		if !strings.Contains(joinedW, "plib2.MakeWriterViaHelper returns a closure: other2.B") {
			t.Errorf("expected MakeWriterViaHelper closure diagnostic, got:\n%s", joinedW)
		}
	})
}
