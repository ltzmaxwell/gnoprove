package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBlindR12_Part2_ReentrancyEscapeAndTypeInvariants(t *testing.T) {
	t.Run("C05_callback_reentry_havoc_without_globals", func(t *testing.T) {
		dir := t.TempDir()
		p := filepath.Join(dir, "vault.gno")
		src := `package vault

type Box struct {
	Val int
}

// @ requires owns(b.Val)
// @ ensures owns(b.Val) && b.Val == n
func (b *Box) Set(n int) { b.Val = n }

type Callback func()

/*@
contract Callback()
  requires true
  ensures  true
@*/

// @ requires owns(b.Val)
// @ requires cb is Callback
// @ ensures owns(b.Val) && b.Val == old(b.Val)
func Check(b *Box, cb Callback) {
	cb()
}
`
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if faults := selfCheck(vpr); len(faults) > 0 {
			t.Fatalf("selfCheck failed: %v", faults)
		}
		if !strings.Contains(vpr, "slot_reentry()") || !strings.Contains(vpr, "exhale acc(b.Box_Val") {
			t.Fatalf("expected reentrancy havoc on b.Box_Val even with zero globals:\n%s", vpr)
		}
	})

	t.Run("C06_exported_and_externally_addressable_struct_not_immutable", func(t *testing.T) {
		dir := t.TempDir()
		p := filepath.Join(dir, "vault.gno")
		src := `package vault

var Exported any

type Box struct {
	secret int
}

type box struct {
	priv int
}

func NewBox(n int) *Box { return &Box{secret: n} }
func NewUnexp(n int) *box { return &box{priv: n} }

type Callback func()

/*@
contract Callback()
  requires true
  ensures  true
@*/

// @ requires owns(b.secret)
// @ requires cb is Callback
// @ ensures owns(b.secret)
func CheckParam(b *Box, cb Callback) {
	cb()
}

// @ requires owns(b.priv)
// @ requires cb is Callback
// @ ensures owns(b.priv)
func CheckUnexpParam(b *box, cb Callback) {
	cb()
}

// @ requires cb is Callback
func CheckEscapedLocal(cb Callback) bool {
	b := &Box{secret: 42}
	Exported = b
	before := b.secret
	cb()
	return b.secret == before
}
`
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if faults := selfCheck(vpr); len(faults) > 0 {
			t.Fatalf("selfCheck failed: %v", faults)
		}
		for _, want := range []string{
			"exhale acc(b.Box_secret",
			"exhale acc(b.box_priv",
		} {
			if !strings.Contains(vpr, want) {
				t.Fatalf("expected havoc %q in:\n%s", want, vpr)
			}
		}
		// CheckEscapedLocal must also havoc b.Box_secret even without rkSet entry.
		idx := strings.Index(vpr, "method CheckEscapedLocal")
		if idx < 0 || !strings.Contains(vpr[idx:], "exhale acc(b.Box_secret") {
			t.Fatalf("expected CheckEscapedLocal to havoc escaped b.Box_secret:\n%s", vpr)
		}
	})

	t.Run("C07_owncallee_named_return_bare_return_escapes", func(t *testing.T) {
		dir := t.TempDir()
		p := filepath.Join(dir, "esc.gno")
		src := `package esc

var Saved *int

// @ requires reads(*p)
// @ ensures reads(*p) && res == p
func leak(p *int) (res *int) {
	res = p
	return
}

type Callback func()

/*@
contract Callback()
  requires true
  ensures  true
@*/

// @ requires cb is Callback
func Check(cb Callback) int {
	x := 1
	Saved = leak(&x)
	cb()
	return x
}
`
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if faults := selfCheck(vpr); len(faults) > 0 {
			t.Fatalf("selfCheck failed: %v", faults)
		}
		if !strings.Contains(vpr, "exhale acc(x_c.ptr_Int") {
			t.Fatalf("expected x_c.ptr_Int havocked after leak(&x) bare named return:\n%s", vpr)
		}
	})

	t.Run("C08_typeinv_pkgvar_init_side_effect_not_const_folded", func(t *testing.T) {
		dir := t.TempDir()
		p := filepath.Join(dir, "tiv.gno")
		src := `// @ invariant Box(b): b.val >= x
package tiv

var x int = -10
var _ = raiseX()

func raiseX() int {
	x = 100
	return 0
}

type Box struct { val int }

// @ requires reads(b.val)
// @ ensures reads(b.val) && result >= x
func (b *Box) Val() int { return b.val }
`
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if faults := selfCheck(vpr); len(faults) > 0 {
			t.Fatalf("selfCheck failed: %v", faults)
		}
		idx := strings.Index(vpr, "method typeInvZero_Box")
		if idx < 0 {
			t.Fatalf("expected typeInvZero_Box in:\n%s", vpr)
		}
		if strings.Contains(vpr[idx:], "globals().glob_x == -10") {
			t.Fatalf("typeInvZero_Box must not assume globals().glob_x == -10 when raiseX writes x:\n%s", vpr[idx:])
		}
	})

	t.Run("C09_and_H04_typeinv_addressed_global_refused", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			src  string
		}{
			{"exported_struct", `package p
// @ invariant Box(b): b.val >= x
type Box struct { val int }
var x int = 0
var xp *int = &x
func (b *Box) Val() int { return b.val }
`},
			{"unexported_struct", `package p
// @ invariant box(b): b.val >= x
type box struct { val int }
var x int = 0
var xp *int = &x
// @ requires v >= x
func NewBox(v int) *box { return &box{val: v} }
// @ requires owns(*xp)
// @ ensures owns(*xp)
func Raise() { *xp = 100 }
func (b *box) Val() int { return b.val }
`},
		} {
			t.Run(tc.name, func(t *testing.T) {
				dir := t.TempDir()
				p := filepath.Join(dir, "t.gno")
				if err := os.WriteFile(p, []byte(tc.src), 0o644); err != nil {
					t.Fatal(err)
				}
				_, tr, err := translatePackage([]string{p}, false)
				if err != nil {
					t.Fatal(err)
				}
				refs := strings.Join(tr.refusals(), "\n")
				if !strings.Contains(refs, "addressed or aliased package variable x") {
					t.Fatalf("expected refusal for addressed global x in type invariant, got:\n%s", refs)
				}
			})
		}
	})
}
