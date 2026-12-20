package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestLeanOutsideCallRuleMatchesTranslator closes the gap between the formal
// rule proved in OutsideCall.lean (docs/vm-core.md §1) and gnoprove's Go
// translator:
//
// After a call that may run outside code, forget everything EXCEPT:
//   1. local scalar variable values (broken by &x or closure capture),
//   2. scalar fields of private objects made here and used only as x.f
//      (broken by passing x, aliasing y := x, taking &x.f, capturing x, or
//      storing x into package state),
//   3. frozen unexported globals written only by init and never addressed
//      (broken by exporting the global, writing it in a closure or another
//      function, or taking its address).
func TestLeanOutsideCallRuleMatchesTranslator(t *testing.T) {
	t.Run("condition1_local_scalar_kept_vs_addressed_or_captured", func(t *testing.T) {
		vpr, tr := translateSrcWithTranslator(t, `package p

type Hook interface{ Ping(f func()) }

func LocalKept(h Hook) int {
	x := 42
	h.Ping(nil)
	return x
}

func LocalAddressed(h Hook) int {
	x := 42
	p := &x
	h.Ping(nil)
	return *p + x
}

func LocalCaptured(h Hook) int {
	x := 42
	h.Ping(func() { x = 7 })
	return x
}
`)
		if len(tr.errs) != 0 {
			t.Fatalf("unexpected refusals: %v", tr.errs)
		}
		if faults := checkEmittedSoundness(vpr, tr); len(faults) != 0 {
			t.Fatalf("soundness faults: %v", faults)
		}

		// Condition 1 holds: plain local x is a Viper value, never boxed/exhaled.
		kept := methodBlock(vpr, "LocalKept")
		if strings.Contains(kept, "exhale acc(x") {
			t.Errorf("plain local x was unnecessarily exhaled:\n%s", kept)
		}

		// Condition 1 broken by &x: x's cell must be forgotten after h.Ping.
		addr := methodBlock(vpr, "LocalAddressed")
		if !strings.Contains(addr, "exhale acc(x_c.ptr_Int, ") {
			t.Errorf("addressed local x was NOT forgotten across outside call:\n%s", addr)
		}

		// Condition 1 broken by closure capture: captured cell must be forgotten.
		capBody := methodBlock(vpr, "LocalCaptured")
		if !strings.Contains(capBody, "exhale acc(x_c.ptr_Int, ") {
			t.Errorf("captured local x was NOT forgotten across outside call:\n%s", capBody)
		}
	})

	t.Run("condition2_private_object_kept_vs_every_escape_shape", func(t *testing.T) {
		vpr, tr := translateSrcWithTranslator(t, `package p

type Box struct{ N int }
type Hook interface{ Ping(b *Box, f func()) }

var stash *Box

func PrivateKept(h Hook) int {
	b := &Box{N: 100}
	h.Ping(nil, nil)
	return b.N
}

func EscapedPassed(h Hook) int {
	b := &Box{N: 100}
	h.Ping(b, nil)
	return b.N
}

func EscapedAliased(h Hook) int {
	b := &Box{N: 100}
	c := b
	h.Ping(nil, nil)
	return c.N
}

func EscapedFieldAddr(h Hook) int {
	b := &Box{N: 100}
	p := &b.N
	h.Ping(nil, nil)
	return *p
}

func EscapedCaptured(h Hook) int {
	b := &Box{N: 100}
	h.Ping(nil, func() { b.N = 7 })
	return b.N
}

func EscapedStored(h Hook) int {
	b := &Box{N: 100}
	stash = b
	h.Ping(nil, nil)
	return b.N
}
`)
		if len(tr.errs) != 0 {
			t.Fatalf("unexpected refusals: %v", tr.errs)
		}
		if faults := checkEmittedSoundness(vpr, tr); len(faults) != 0 {
			t.Fatalf("soundness faults: %v", faults)
		}

		// Private object keeps b.Box_N across h.Ping.
		kept := methodBlock(vpr, "PrivateKept")
		if strings.Contains(kept, "exhale acc(b.Box_N, ") || strings.Contains(kept, "Box_N, perm(") {
			t.Errorf("private object b.N was forgotten despite obeying Condition 2:\n%s", kept)
		}

		// Every way of breaking Condition 2 must forget Box_N (or its addressed
		// field cell Box_N.ptr_Int) across h.Ping.
		for _, fn := range []string{
			"EscapedPassed",
			"EscapedAliased",
			"EscapedFieldAddr",
			"EscapedCaptured",
			"EscapedStored",
		} {
			body := methodBlock(vpr, fn)
			callIdx := strings.Index(body, "Hook_Ping(")
			if callIdx < 0 {
				t.Fatalf("%s: Hook_Ping call missing:\n%s", fn, body)
			}
			after := body[callIdx:]
			if !strings.Contains(after, "exhale acc(b.Box_N") && !strings.Contains(after, "exhale acc(c.Box_N") {
				t.Errorf("%s broke Condition 2 but did NOT forget Box_N after Hook_Ping:\n%s", fn, body)
			}
		}
	})

	t.Run("condition3_frozen_global_kept_vs_exported_written_or_addressed", func(t *testing.T) {
		vpr, tr := translateSrcWithTranslator(t, `package p

type Hook interface{ Ping(f func(int)) }

var (
	hidden   = 100
	Public   = 100
	written  = 100
	mutated  = 100
	addrGlob = 100
)

func Mutate() { mutated = 7 }
func TakeAddr() *int { return &addrGlob }
func Zero(p *int) { *p = 7 }

func FrozenKept(h Hook) int {
	h.Ping(nil)
	return hidden
}

func ExportedForgotten(h Hook) int {
	h.Ping(nil)
	return Public
}

func ClosureWrittenForgotten(h Hook) int {
	h.Ping(func(n int) { written = n })
	return written
}

func FunctionWrittenForgotten(h Hook) int {
	h.Ping(nil)
	return mutated
}

func AddressedGlobalForgotten(h Hook) int {
	h.Ping(nil)
	return addrGlob
}
`)
		if len(tr.errs) != 0 {
			t.Fatalf("unexpected refusals: %v", tr.errs)
		}
		if faults := checkEmittedSoundness(vpr, tr); len(faults) != 0 {
			t.Fatalf("soundness faults: %v", faults)
		}

		// Frozen unexported global hidden is encoded as a pure constant function glob_hidden().
		kept := methodBlock(vpr, "FrozenKept")
		if !strings.Contains(kept, "glob_hidden()") || strings.Contains(kept, "exhale acc(globals().glob_hidden") {
			t.Errorf("frozen unexported global hidden was not kept:\n%s", kept)
		}

		// Exported global Public must be forgotten because an outside caller can
		// pass &p.Public into Zero(p *int), even though nothing names Public.
		exp := methodBlock(vpr, "ExportedForgotten")
		if !strings.Contains(exp, "exhale acc(globals().glob_Public, ") &&
			!strings.Contains(exp, "exhale acc(globals().glob_Public.ptr_Int, ") {
			t.Errorf("exported global Public was NOT forgotten across outside call:\n%s", exp)
		}

		// Closure-written unexported global must be forgotten.
		clos := methodBlock(vpr, "ClosureWrittenForgotten")
		if !strings.Contains(clos, "exhale acc(globals().glob_written, ") {
			t.Errorf("closure-written global written was NOT forgotten across outside call:\n%s", clos)
		}

		// Function-written unexported global must be forgotten.
		mut := methodBlock(vpr, "FunctionWrittenForgotten")
		if !strings.Contains(mut, "exhale acc(globals().glob_mutated, ") {
			t.Errorf("mutated global mutated was NOT forgotten across outside call:\n%s", mut)
		}

		// Addressed unexported global must forget its value cell (glob_addrGlob.ptr_Int)
		// and NEVER forget its immutable cell pointer (glob_addrGlob).
		addr := methodBlock(vpr, "AddressedGlobalForgotten")
		if !strings.Contains(addr, "exhale acc(globals().glob_addrGlob.ptr_Int, ") {
			t.Errorf("addressed global addrGlob's value cell was NOT forgotten:\n%s", addr)
		}
		if strings.Contains(addr, "exhale acc(globals().glob_addrGlob, ") {
			t.Errorf("addressed global addrGlob's cell pointer was erroneously forgotten:\n%s", addr)
		}
	})
}

// TestVMCoreRulesMatchTranslator compares the written GnoVM core subset rules
// (docs/vm-core.md and oracle/vmcore) against what gnoprove's Go translator
// actually emits into Viper.
func TestVMCoreRulesMatchTranslator(t *testing.T) {
	vpr, tr := translateSrcWithTranslator(t, `package vmcheck

// @ requires d != 0
// @ nopanic
func DivRem(a, d int) (int, int) {
	return a / d, a % d
}

func WrapSizes(a int64, b int8, c uint8) (int64, int8, uint8) {
	return a + 1, b + 1, c - 1
}

func Utf8Bytes() int {
	s := "héé"
	return len(s)
}

func ArrayDetach() int {
	a := [2]int{1, 2}
	b := a
	b[0] = 99
	return a[0]
}
`)
	if len(tr.errs) != 0 {
		t.Fatalf("unexpected refusals: %v", tr.errs)
	}
	if faults := selfCheckWithTranslator(vpr, tr); len(faults) != 0 {
		t.Fatalf("selfCheck faults: %v", faults)
	}
	if flt, bits := detectCoreDomains(vpr); flt || bits {
		t.Errorf("core-only GnoVM fixture flagged non-core domain: flt=%v bits=%v", flt, bits)
	}

	// 1. Truncating division/remainder + MinInt/-1 wrapping + nopanic div-by-zero assertion.
	divBody := methodBlock(vpr, "DivRem")
	for _, want := range []string{"gnoQuo(", "gnoRem(", "wrapI64(", "assert d != 0 // nopanic: division"} {
		if !strings.Contains(divBody, want) {
			t.Errorf("DivRem missing GnoVM rule encoding %q:\n%s", want, divBody)
		}
	}

	// 2. Sized two's-complement wrapping for int64, int8, uint8.
	wrapBody := methodBlock(vpr, "WrapSizes")
	for _, want := range []string{"wrapI64(", "wrapI8(", "wrapU8("} {
		if !strings.Contains(wrapBody, want) {
			t.Errorf("WrapSizes missing GnoVM wrapping %q:\n%s", want, wrapBody)
		}
	}

	// 3. UTF-8 byte sequence literal for "héé" (5 bytes: 104, 195, 169, 195, 169).
	if !strings.Contains(vpr, "Seq(104, 195, 169, 195, 169)") {
		t.Errorf("emitted Viper missing 5-byte UTF-8 Seq literal for \"héé\"")
	}
	utf8Body := methodBlock(vpr, "Utf8Bytes")
	if !strings.Contains(utf8Body, "res0 := |s|") {
		t.Errorf("Utf8Bytes missing byte-length encoding |s|:\n%s", utf8Body)
	}

	// 4. Fixed-size array copy uses value Seq update (b := b[0 := 99]), leaving a untouched.
	arrBody := methodBlock(vpr, "ArrayDetach")
	if !strings.Contains(arrBody, "b := a") || !strings.Contains(arrBody, "b := b[0 := 99]") {
		t.Errorf("ArrayDetach did not encode detached value array copy:\n%s", arrBody)
	}
}

func findGnoBin(t *testing.T) (string, string) {
	t.Helper()
	bin := os.Getenv("GNOBIN")
	if bin == "" {
		if abs, err := filepath.Abs("bin/gno"); err == nil {
			if _, stErr := os.Stat(abs); stErr == nil {
				bin = abs
			}
		}
	}
	if bin == "" {
		// In a git worktree (.claude/worktrees/<name>), fall back to the main checkout's bin/gno.
		for _, rel := range []string{"../../bin/gno", "../../../bin/gno"} {
			if abs, err := filepath.Abs(rel); err == nil {
				if _, stErr := os.Stat(abs); stErr == nil {
					bin = abs
					break
				}
			}
		}
	}
	if bin == "" {
		if os.Getenv("CI") != "" {
			t.Fatalf("CI=true but no gno binary found (set GNOBIN or build bin/gno)")
		}
		t.Skip("no local gno binary (set GNOBIN or build bin/gno); check-premises.sh runs oracle/vmcore")
	}
	gnoRoot := os.Getenv("GNOROOT")
	if gnoRoot == "" {
		gnoRoot = "../gno"
	}
	return bin, gnoRoot
}

// TestOracleVMCoreRunsOnGnoVM verifies that oracle/vmcore passes directly on
// the real GnoVM when a gno binary is available (GNOBIN or repo bin/gno).
func TestOracleVMCoreRunsOnGnoVM(t *testing.T) {
	bin, gnoRoot := findGnoBin(t)
	cmd := exec.Command(bin, "test", ".")
	cmd.Dir = "oracle/vmcore"
	cmd.Env = append(os.Environ(), "GNOROOT="+gnoRoot)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("oracle/vmcore failed on real GnoVM:\n%s\nerr: %v", string(out), err)
	}
}

// TestCrossRealmOutsideCallOnRealGnoVM runs a two-realm program on the real
// GnoVM (gno.land/r/test/ours calling into gno.land/r/test/peer across a real
// cross(cur) boundary) to validate the OutsideCall rules from docs/vm-core.md:
//   - private object & frozen unexported global survive the cross-realm call,
//   - peer calling back into ours.Zero(&ours.Public) mutates Public,
//   - peer calling a closure from ours mutates ours's unexported global,
//   - peer calling ours.Zero(&b.N) on a handed-out Box mutates b.N,
//   - peer attempting to mutate ours.Public directly without crossing into ours
//     is rejected by GnoVM's cross-realm write-ownership check.
func TestCrossRealmOutsideCallOnRealGnoVM(t *testing.T) {
	bin, gnoRoot := findGnoBin(t)
	ws := t.TempDir()
	write := func(rel, content string) {
		t.Helper()
		p := filepath.Join(ws, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	write("gnowork.toml", "")

	// Realm 1: ours (holds private/frozen/exported/closure-written state)
	write("ours/gnomod.toml", "module = \"gno.land/r/test/ours\"\n\ngno = \"0.9\"\n")
	write("ours/ours.gno", `package ours

type Box struct{ N int }

func (b *Box) Set(n int) {
	b.N = n
}

var (
	hidden  = 100
	Public  = 100
	written = 100
	hook    func(cur realm, b *Box, f func(int))
)

func SetHook(cur realm, h func(cur realm, b *Box, f func(int))) {
	hook = h
}

func Zero(cur realm, p *int) {
	*p = 7
}

func RunKeeps(cur realm) (int, int) {
	b := &Box{N: 100}
	if hook != nil {
		hook(cross(cur), nil, nil)
	}
	return b.N, hidden
}

func RunExported(cur realm) int {
	Public = 100
	if hook != nil {
		hook(cross(cur), nil, nil)
	}
	return Public
}

func RunClosure(cur realm) int {
	written = 100
	if hook != nil {
		hook(cross(cur), nil, func(n int) { written = n })
	}
	return written
}

func RunHanded(cur realm) int {
	b := &Box{N: 100}
	if hook != nil {
		hook(cross(cur), b, nil)
	}
	return b.N
}
`)

	// Realm 2: peer (distinct realm that calls back into ours across realm boundary)
	write("peer/gnomod.toml", "module = \"gno.land/r/test/peer\"\n\ngno = \"0.9\"\n")
	write("peer/peer.gno", `package peer

import "gno.land/r/test/ours"

func ArmExported(cur realm) {
	ours.SetHook(cross(cur), func(cur realm, _ *ours.Box, _ func(int)) {
		ours.Zero(cross(cur), &ours.Public)
	})
}

func ArmClosure(cur realm) {
	ours.SetHook(cross(cur), func(cur realm, _ *ours.Box, f func(int)) {
		if f != nil {
			f(7)
		}
	})
}

func ArmHanded(cur realm) {
	ours.SetHook(cross(cur), func(cur realm, b *ours.Box, _ func(int)) {
		if b != nil {
			ours.Zero(cross(cur), &b.N)
		}
	})
}

// ArmMethodHandedWrite mutates the handed-out *ours.Box via its non-crossing
// method b.Set(42) directly from peer's code (GnoVM borrow rule: methods on a
// foreign object may mutate it even without crossing back into ours).
func ArmMethodHandedWrite(cur realm) {
	ours.SetHook(cross(cur), func(cur realm, b *ours.Box, _ func(int)) {
		if b != nil {
			b.Set(42)
		}
	})
}

// ArmDirectHandedWrite attempts to directly assign b.N = 42 on a handed-out
// *ours.Box in peer's own code (without a method or crossing function); GnoVM
// aborts with a readonly-tainted-object panic.
func ArmDirectHandedWrite(cur realm) {
	ours.SetHook(cross(cur), func(cur realm, b *ours.Box, _ func(int)) {
		if b != nil {
			b.N = 42
		}
	})
}
`)

	// Realm 3: peerbad attempts to directly mutate ours.Public without crossing
	// into ours; GnoVM rejects this at preprocess time.
	write("peerbad/gnomod.toml", "module = \"gno.land/r/test/peerbad\"\n\ngno = \"0.9\"\n")
	write("peerbad/peerbad.gno", `package peerbad

import "gno.land/r/test/ours"

func DirectWriteForeign(cur realm) {
	ours.Public = 99
}
`)
	write("peerbad/peerbad_test.gno", `package peerbad

import "testing"

func TestDirectWrite(t *testing.T) {}
`)

	// Runner package with filetest verifying all four cross-realm behaviors.
	write("run/gnomod.toml", "module = \"gno.land/r/test/run\"\n\ngno = \"0.9\"\n")
	write("run/run.gno", "package run\n")
	write("run/z_cross_filetest.gno", `// PKGPATH: gno.land/r/test/run/exec
package exec

import (
	"gno.land/r/test/ours"
	"gno.land/r/test/peer"
)

func main(cur realm) {
	peer.ArmExported(cross(cur))
	bn, hid := ours.RunKeeps(cross(cur))
	pub := ours.RunExported(cross(cur))

	peer.ArmClosure(cross(cur))
	wr := ours.RunClosure(cross(cur))

	peer.ArmHanded(cross(cur))
	hb := ours.RunHanded(cross(cur))

	peer.ArmMethodHandedWrite(cross(cur))
	mhb := ours.RunHanded(cross(cur))

	println("keeps", bn, hid, "exported", pub, "closure", wr, "handed", hb, "handedmethod", mhb)
}

// Output:
// keeps 100 100 exported 7 closure 7 handed 7 handedmethod 42
`)
	write("run/z_direct_handed_panic_filetest.gno", `// PKGPATH: gno.land/r/test/run/directhanded
package directhanded

import (
	"gno.land/r/test/ours"
	"gno.land/r/test/peer"
)

func main(cur realm) {
	peer.ArmDirectHandedWrite(cross(cur))
	_ = ours.RunHanded(cross(cur))
}

// Error:
// cannot directly modify readonly tainted object (use a method or crossing function): b<VPBlock(2,1)>.N
`)

	cmd := exec.Command(bin, "test", ".")
	cmd.Dir = filepath.Join(ws, "run")
	cmd.Env = append(os.Environ(), "GNOROOT="+gnoRoot)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("two-realm OutsideCall test failed on real GnoVM:\n%s\nerr: %v", string(out), err)
	}

	// Verify that direct mutation of a foreign realm's exported global is
	// rejected by GnoVM itself.
	badCmd := exec.Command(bin, "test", ".")
	badCmd.Dir = filepath.Join(ws, "peerbad")
	badCmd.Env = append(os.Environ(), "GNOROOT="+gnoRoot)
	badOut, badErr := badCmd.CombinedOutput()
	if badErr == nil {
		t.Fatalf("expected GnoVM to reject direct foreign-realm global mutation, but it succeeded:\n%s", string(badOut))
	}
	if !strings.Contains(string(badOut), "cannot directly mutate gno.land/r/test/ours.Public from gno.land/r/test/peerbad") {
		t.Fatalf("unexpected GnoVM rejection for direct foreign-realm mutation:\n%s", string(badOut))
	}
}
