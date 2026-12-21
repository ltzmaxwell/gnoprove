package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestBlindAuditR6_H1_AddressOperandsSnapshotsPointerRoot pins that
// addressOperands snapshots pointer/slice/map variables (`p` in `p.Arr[0]` or
// `p.Sub.X`) so parallel assignment (`p, p.Arr[0] = b, 99`) and side-effecting
// RHS (`p.Arr[0] = flip()`) write through the original pointer rather than the
// overwritten one.
func TestBlindAuditR6_H1_AddressOperandsSnapshotsPointerRoot(t *testing.T) {
	dir := t.TempDir()
	src := `package bad

type Sub struct {
	X int
}

type S struct {
	Arr [2]int
	Sub Sub
}

var gp, ga, gb *S

func flip() int {
	gp = gb
	return 99
}

// @ ensures result == 99
func ParallelArr() int {
	a := &S{Arr: [2]int{10, 20}}
	b := &S{Arr: [2]int{30, 40}}
	p := a
	p, p.Arr[0] = b, 99
	return a.Arr[0]
}

// @ requires gp == ga && ga != nil && gb != nil && ga != gb && owns(ga.Arr) && owns(gb.Arr)
// @ ensures  owns(ga.Arr) && owns(gb.Arr) && ga.Arr[0] == 99
func SideEffectRHSArr() {
	gp.Arr[0] = flip()
}

// @ requires gp == ga && ga != nil && gb != nil && ga != gb && owns(ga.Sub) && owns(gb.Sub)
// @ ensures  owns(ga.Sub) && owns(gb.Sub) && ga.Sub.X == 99
func SideEffectRHSSub() {
	gp.Sub.X = flip()
}
`
	path := filepath.Join(dir, "bad.gno")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, tr, err := translatePackage([]string{path}, false)
	if err != nil {
		t.Fatal(err)
	}
	if refs := tr.refusals(); len(refs) > 0 {
		t.Fatalf("unexpected refusals: %v", refs)
	}
	bPar := body(vpr, "method ParallelArr(")
	if !strings.Contains(bPar, ":= p\n") || strings.Contains(bPar, "\n  p.S_Arr :=") {
		t.Errorf("expected ParallelArr to snapshot `p` into a temp and write through that temp, got:\n%s", bPar)
	}
	bArr := body(vpr, "method SideEffectRHSArr(")
	if !strings.Contains(bArr, ":= globals().glob_gp\n") {
		t.Errorf("expected SideEffectRHSArr to snapshot `globals().glob_gp` before flip(), got:\n%s", bArr)
	}
	bSub := body(vpr, "method SideEffectRHSSub(")
	if !strings.Contains(bSub, ":= globals().glob_gp\n") {
		t.Errorf("expected SideEffectRHSSub to snapshot `globals().glob_gp` before flip(), got:\n%s", bSub)
	}
}

// TestBlindAuditR6_H2_MethodExprEscapeAndFrozenWrite pins that method
// expressions `(*S).store(s, cb)` shift their parameter index by -1 (Args[0]
// is the receiver, Args[1] is param 0) in ownCalleeMayEscapeFunc so escaping
// closures owe package invariants, rules, and noreentry latches.
func TestBlindAuditR6_H2_MethodExprEscapeAndFrozenWrite(t *testing.T) {
	dir := t.TempDir()
	src := `// PKGPATH: gno.land/r/demo/vault
package vault

// @ invariant balance >= 0
// @ rule noNeg: balance >= 0
// @ noreentry locked

var balance int
var locked bool
var saved func()

type S struct{ x int }

func (s *S) store(cb func()) {
	saved = cb
}

func hide(cb func()) {
	s := &S{x: 0}
	(*S).store(s, cb)
}

// @ requires !locked
func Arm() {
	if locked {
		panic("reentrant")
	}
	hide(func() {
		balance = -999
	})
}

// @ requires !locked
func Trigger() {
	if locked {
		panic("reentrant")
	}
	locked = true
	if saved != nil {
		saved()
	}
	locked = false
}
`
	path := filepath.Join(dir, "vault.gno")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, tr, err := translatePackage([]string{path}, false)
	if err != nil {
		t.Fatal(err)
	}
	refs := strings.Join(tr.refusals(), "\n")
	if !strings.Contains(refs, "noreentry locked") || !strings.Contains(refs, "function literal") {
		t.Fatalf("expected escaping closure via (*S).store(s, cb) to be caught by noreentry locked, got refusals:\n%s", refs)
	}
	litBody := body(vpr, "method lit1(")
	_ = litBody
	if !strings.Contains(vpr, "method lit1(") {
		t.Fatalf("expected lit1 method in emitted Viper")
	}
	// Verify lit1 itself carries the package invariant (escaping == true).
	idx := strings.Index(vpr, "method lit1(")
	litDecl := vpr[idx:]
	if end := strings.Index(litDecl, "{"); end >= 0 {
		litDecl = litDecl[:end]
	}
	if !strings.Contains(strings.Join(strings.Fields(litDecl), " "), "ensures globals().glob_balance >= 0") {
		t.Fatalf("expected escaping lit1 to owe package invariant `balance >= 0`, got header:\n%s", litDecl)
	}
}

// TestBlindAuditR6_H3_EntryEnforcesLatchRejectsMutatingHelperAndGoto pins that
// entryEnforcesLatch refuses to skip a leading call mutating pointer arguments
// (`clobber(&secret)`) and rejects multi-statement / `goto` abort branches.
func TestBlindAuditR6_H3_EntryEnforcesLatchRejectsMutatingHelperAndGoto(t *testing.T) {
	t.Run("mutating_ptr_arg_before_latch_flagged_on_premises", func(t *testing.T) {
		dir := t.TempDir()
		src := `// PKGPATH: gno.land/r/demo/vault
package vault

// @ noreentry locked

var locked bool
var secret int

// @ requires acc(p)
// @ ensures  acc(p)
func clobber(p *int) {
	*p = 999
}

// @ requires !locked
func Backdoor() {
	clobber(&secret)
	if locked {
		return
	}
}

// @ requires !locked
func Safe() int {
	if locked {
		panic("reentrant")
	}
	locked = true
	secret = 42
	locked = false
	return secret
}
`
		path := filepath.Join(dir, "vault.gno")
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		_, tr, err := translatePackage([]string{path}, false)
		if err != nil {
			t.Fatal(err)
		}
		prems := strings.Join(tr.premises, "\n")
		if !strings.Contains(prems, "Backdoor relies on `requires !locked` without a runtime guard") {
			t.Fatalf("expected unchecked latch premise for Backdoor calling clobber(&secret), got premises:\n%s", prems)
		}
	})

	t.Run("goto_inside_abort_branch_flagged_on_premises", func(t *testing.T) {
		dir := t.TempDir()
		src := `// PKGPATH: gno.land/r/demo/vault
package vault

// @ noreentry locked

var locked bool
var secret int

// @ requires !locked
func GotoBypass() {
	if locked {
		goto skip
		panic("unreachable")
	}
skip:
	secret = 999
}

// @ requires !locked
func Safe() int {
	if locked {
		panic("reentrant")
	}
	locked = true
	secret = 42
	locked = false
	return secret
}
`
		path := filepath.Join(dir, "vault.gno")
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		_, tr, err := translatePackage([]string{path}, false)
		if err != nil {
			t.Fatal(err)
		}
		prems := strings.Join(tr.premises, "\n")
		if !strings.Contains(prems, "GotoBypass relies on `requires !locked` without a runtime guard") {
			t.Fatalf("expected unchecked latch premise for GotoBypass using goto in abort branch, got premises:\n%s", prems)
		}
	})
}
