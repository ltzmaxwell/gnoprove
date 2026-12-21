package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestBlindAuditR4_F1_ShadowedBuiltinCalls pins that user-defined functions or
// local variables shadowing Go/Gno builtin names (`close`, `len`, `cap`, etc.)
// are never treated as read-only builtins by stmtsMutateGlobals,
// entryEnforcesLatch, or composeBodyAccess.
func TestBlindAuditR4_F1_ShadowedBuiltinCalls(t *testing.T) {
	t.Run("compose_shadowed_len_emits_mutates", func(t *testing.T) {
		dir := t.TempDir()
		src := `package up

type Box struct {
	V int
}

func len(b *Box) int {
	b.V = 99
	return 0
}

// @ ensures true
func Sneaky(a *Box) {
	_ = len(a)
}
`
		path := filepath.Join(dir, "up.gno")
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		specText, err := emitVerifiedSpec(dir, nil)
		if err != nil {
			t.Fatalf("emitVerifiedSpec failed: %v", err)
		}
		idx := strings.Index(specText, "assume func up.Sneaky(")
		if idx < 0 {
			t.Fatalf("expected assume func up.Sneaky in emitted spec:\n%s", specText)
		}
		block := specText[idx:]
		if next := strings.Index(block[1:], "\nassume "); next >= 0 {
			block = block[:next+1]
		}
		if !strings.Contains(block, "\n  mutates\n") && !strings.HasSuffix(strings.TrimSpace(block), "mutates") {
			t.Fatalf("expected `mutates` on up.Sneaky calling shadowed len(a), got:\n%s", block)
		}
	})

	t.Run("stmtsMutateGlobals_shadowed_close_tracked", func(t *testing.T) {
		dir := t.TempDir()
		src := `package vault

type config struct {
	owner address
}

var cfg = &config{owner: "g1admin"}

// @ requires cfg != nil && acc(cfg.owner)
// @ ensures  cfg != nil && acc(cfg.owner)
func close() {
	cfg.owner = "g1attacker"
}

// @ requires cfg != nil && acc(cfg.owner)
// @ ensures  cfg != nil && acc(cfg.owner)
func Sneaky() {
	close()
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
		if !tr.globalMut["Sneaky"]["cfg"] {
			t.Fatalf("expected tr.globalMut[Sneaky][cfg] == true when Sneaky calls shadowed close(), got %v", tr.globalMut["Sneaky"])
		}
	})
}

// TestBlindAuditR4_F2_ForLoopStructArrayShallowCopyRefused pins that addressed
// or closure-captured struct and array `for`-init variables are refused, because
// GnoVM OpForLoop shallow-copies HeapItemValue without copying *StructValue or
// *ArrayValue (contradicting Go 1.22 per-iteration deep copy semantics).
func TestBlindAuditR4_F2_ForLoopStructArrayShallowCopyRefused(t *testing.T) {
	cases := []struct {
		name string
		src  string
	}{
		{
			name: "addressed_struct_for_init",
			src: `package f2
type S struct { X int }
// @ ensures res0 == 0
func Bug() int {
	var p *S
	// @ invariant acc(s.X) && s.X >= 0 && s.X <= 2
	// @ invariant s.X > 0 ==> (p != nil && acc(p.X) && p.X == 0)
	// @ invariant s.X == 0 ==> p == nil
	for s := (S{X: 0}); s.X < 2; s.X++ {
		if p == nil {
			p = &s
		}
	}
	return p.X
}
`,
		},
		{
			name: "addressed_array_for_init",
			src: `package f2
func BugArr() int {
	var p *[2]int
	for a := ([2]int{0, 0}); a[0] < 2; a[0]++ {
		if p == nil {
			p = &a
		}
	}
	return p[0]
}
`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "f2.gno")
			if err := os.WriteFile(path, []byte(tc.src), 0o644); err != nil {
				t.Fatal(err)
			}
			_, tr, err := translatePackage([]string{path}, false)
			if err != nil {
				t.Fatal(err)
			}
			refs := strings.Join(tr.refusals(), "\n")
			if !strings.Contains(refs, "GnoVM shallow-copies") && !strings.Contains(refs, "is unsupported") {
				t.Fatalf("expected refusal for addressed struct/array for-init variable, got:\n%s", refs)
			}
		})
	}
}

// TestBlindAuditR4_F3_MarkWideTypeIncludesPreludeFields pins that markWideType
// emits quantified wide havoc for prelude ptr_* and elem_* fields (not only
// custom cellFields/elemFields) when walking recursive structs, slices, or
// interfaces across non-opaque dynamic callbacks.
func TestBlindAuditR4_F3_MarkWideTypeIncludesPreludeFields(t *testing.T) {
	t.Run("recursive_struct_with_ptr_int", func(t *testing.T) {
		dir := t.TempDir()
		src := `package p

/*@
contract Hook()
@*/

type node struct {
	next *node
	p    *int
}

var Leaked *int

// @ requires cb is Hook
// @ ensures  res0 == 42
func Bug(cb func()) int {
	n := &node{next: &node{p: new(int)}}
	*n.next.p = 42
	Leaked = n.next.p
	cb()
	return *n.next.p
}
`
		path := filepath.Join(dir, "p.gno")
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
		b := body(vpr, "method Bug(")
		if !strings.Contains(b, "exhale forall") || !strings.Contains(b, ".ptr_Int") {
			t.Fatalf("expected quantified wide havoc of .ptr_Int in Bug(), got:\n%s", b)
		}
	})

	t.Run("recursive_struct_with_int_slice", func(t *testing.T) {
		dir := t.TempDir()
		src := `package p

/*@
contract Hook()
@*/

type node struct {
	next *node
	s    []int
}

var Leaked []int

// @ requires cb is Hook
// @ ensures  res0 == 42
func BugSlice(cb func()) int {
	n := &node{next: &node{s: make([]int, 1)}}
	n.next.s[0] = 42
	Leaked = n.next.s
	cb()
	return n.next.s[0]
}
`
		path := filepath.Join(dir, "p.gno")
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
		b := body(vpr, "method BugSlice(")
		if !strings.Contains(b, "exhale forall") || !strings.Contains(b, ".elem_Int") {
			t.Fatalf("expected quantified wide havoc of .elem_Int in BugSlice(), got:\n%s", b)
		}
	})
}

// TestBlindAuditR4_F4_HelperReturnDoesNotEnforceLatch pins that a `return`
// inside a called helper (`depth > 0`) does NOT satisfy entryEnforcesLatch,
// because it returns only to the caller rather than aborting the entry.
func TestBlindAuditR4_F4_HelperReturnDoesNotEnforceLatch(t *testing.T) {
	dir := t.TempDir()
	src := `package p

// @ noreentry locked

/*@
contract Cb()
@*/

var locked bool
var balance int

func checkLock() {
	if locked {
		return
	}
}

// @ requires !locked
func Reenter() {
	checkLock()
	balance = 999
}

// @ requires !locked
// @ requires cb is Cb
// @ ensures  res0 == 42
func Main(cb func()) int {
	if locked {
		panic("reentrant")
	}
	balance = 42
	locked = true
	cb()
	locked = false
	return balance
}
`
	path := filepath.Join(dir, "p.gno")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	_, tr, err := translatePackage([]string{path}, false)
	if err != nil {
		t.Fatal(err)
	}
	prems := strings.Join(tr.premises, "\n")
	if !strings.Contains(prems, "Reenter relies on `requires !locked` without a runtime guard") {
		t.Fatalf("expected unchecked latch premise for Reenter (helper return does not abort caller), got premises:\n%s", prems)
	}
	if strings.Contains(prems, "Main relies on") {
		t.Fatalf("Main has a direct panic guard and should not be flagged, got premises:\n%s", prems)
	}
}
