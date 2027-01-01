package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBlindR14_InterRealmHardening(t *testing.T) {
	t.Run("CORE_08_realm_persist_via_method_receiver_refused", func(t *testing.T) {
		dir := t.TempDir()
		src := `// PKGPATH: gno.land/r/demo/persistbypass
package persistbypass
type Wrap struct { R any }
var Saved any
// @ requires w != nil && owns(w.R)
// @ ensures owns(w.R)
func (w *Wrap) persist() { Saved = w.R }
// @ requires w != nil && reads(w.R, 1/2)
// @ ensures reads(w.R, 1/2)
func (w *Wrap) readOnly() bool { return w.R != nil }
func LeakViaRecv(cur realm) int {
	w := &Wrap{R: cur}
	w.persist()
	return 1
}
func SafeReadOnly(cur realm) bool {
	w := &Wrap{R: cur}
	return w.readOnly()
}
`
		f := filepath.Join(dir, "persist.gno")
		if err := os.WriteFile(f, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		_, tr, err := translatePackage([]string{f}, false)
		if err != nil {
			t.Fatal(err)
		}
		refs := strings.Join(tr.refusals(), "\n")
		if !strings.Contains(refs, "cannot persist realm value") {
			t.Fatalf("expected persistence refusal on w.persist(), got %q", refs)
		}
		if strings.Contains(refs, "readOnly") {
			t.Fatalf("read-only method w.readOnly() should not be refused, got %q", refs)
		}
	})

	t.Run("CORE_09_launder_container_slice_holder_map_asserts_rlm", func(t *testing.T) {
		dir := setupRealmsTempDir(t, map[string]string{
			"lplib.gno": `// PKGPATH: gno.land/p/demo/r14lplib
package lplib
type Box struct { V int }
type Holder struct { B *Box }
func MutateSlice(s []*Box) { s[0].V = 99 }
func MutateHolder(h *Holder) { h.B.V = 99 }
func MutateMap(m map[string]*Box) { m["k"].V = 99 }
`,
			"owner.gno": `// PKGPATH: gno.land/r/demo/r14owner
package owner
import lplib "gno.land/p/demo/r14lplib"
var Shared = &lplib.Box{V: 1}
func GetBox() *lplib.Box { return Shared }
`,
			"attacker.gno": `// PKGPATH: gno.land/r/demo/r14attacker
package attacker
import (
	lplib "gno.land/p/demo/r14lplib"
	owner "gno.land/r/demo/r14owner"
)
func LaunderViaSlice(cur realm) {
	b := owner.GetBox()
	s := []*lplib.Box{b}
	lplib.MutateSlice(s)
}
func LaunderViaHolder(cur realm) {
	b := owner.GetBox()
	h := &lplib.Holder{B: b}
	lplib.MutateHolder(h)
}
func LaunderViaMap(cur realm) {
	b := owner.GetBox()
	m := map[string]*lplib.Box{"k": b}
	lplib.MutateMap(m)
}
`,
		})
		vpr, _, err := translatePackage([]string{filepath.Join(dir, "attacker.gno")}, false)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"rlm(aloc(s.slice_arr,", "rlm(h.lplib_Holder_B) == 1", "rlm(m.map_Str_Ref["} {
			if !strings.Contains(vpr, want) {
				t.Fatalf("expected container launder check %q in attacker.vpr:\n%s", want, vpr)
			}
		}
		if faults := selfCheck(vpr); len(faults) > 0 {
			t.Fatalf("selfCheck failed: %v", faults)
		}
	})

	t.Run("CORE_10_foreign_write_checks_p_ptr_slice_and_map", func(t *testing.T) {
		dir := setupRealmsTempDir(t, map[string]string{
			"fplib.gno": `// PKGPATH: gno.land/p/demo/r14fplib
package fplib
type PBox struct { V int }
`,
			"target.gno": `// PKGPATH: gno.land/r/demo/r14target
package target
import fplib "gno.land/p/demo/r14fplib"
func MutatePBox(cur realm, b *fplib.PBox) { b.V = 99 }
func MutateSlice(cur realm, s []int) { s[0] = 99 }
func MutateMap(cur realm, m map[string]int) { m["k"] = 99 }
`,
			"sender.gno": `// PKGPATH: gno.land/r/demo/r14sender
package sender
import (
	fplib "gno.land/p/demo/r14fplib"
	target "gno.land/r/demo/r14target"
)
func SendPBox(cur realm) {
	b := &fplib.PBox{V: 1}
	target.MutatePBox(cross(cur), b)
}
func SendSlice(cur realm) {
	s := []int{1}
	target.MutateSlice(cross(cur), s)
}
func SendMap(cur realm) {
	m := map[string]int{"k": 1}
	target.MutateMap(cross(cur), m)
}
`,
		})
		vpr, _, err := translatePackage([]string{filepath.Join(dir, "sender.gno")}, false)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"assert (b != null ==> rlm(b) == 2)", "assert (s != null ==> rlm(s) == 2)", "assert (m != null ==> rlm(m) == 2)"} {
			if !strings.Contains(vpr, want) {
				t.Fatalf("expected foreignWriteCall assertion %q in sender.vpr:\n%s", want, vpr)
			}
		}
		if faults := selfCheck(vpr); len(faults) > 0 {
			t.Fatalf("selfCheck failed: %v", faults)
		}
	})

	t.Run("CORE_11_frozen_p_composite_lit_and_pkg_var_closure_refused", func(t *testing.T) {
		dir := setupRealmsTempDir(t, map[string]string{
			"frozlib.gno": `// PKGPATH: gno.land/p/demo/r14frozlib
package frozlib
type Box struct { V int }
type Holder struct { B *Box }
var GlobalBox = &Box{V: 1}
var Count int
var mut = func() { Count++ }
func (h *Holder) Mutate() { h.B.V = 99 }
func Bump() { mut() }
`,
			"frozcaller.gno": `// PKGPATH: gno.land/r/demo/r14frozcaller
package frozcaller
import frozlib "gno.land/p/demo/r14frozlib"
func BypassCompositeLit(cur realm) {
	(&frozlib.Holder{B: frozlib.GlobalBox}).Mutate()
}
func BypassPkgVarClosure(cur realm) {
	frozlib.Bump()
}
`,
		})
		_, tr, err := translatePackage([]string{filepath.Join(dir, "frozcaller.gno")}, false)
		if err != nil {
			t.Fatal(err)
		}
		refs := strings.Join(tr.refusals(), "\n")
		if !strings.Contains(refs, "Mutate writes the frozen state") || !strings.Contains(refs, "frozlib.Bump may run a method on a start value of gno.land/p/demo/r14frozlib, or a function one holds") {
			t.Fatalf("expected both composite-lit and pkg-var closure frozen /p/ refusals, got %q", refs)
		}
	})
}
