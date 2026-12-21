package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestBlindAuditR3_E1_ValueRecvSharedField pins all value-receiver copy-aliasing
// bypasses when a struct holds a heap-backed field (addressed or with pointer
// methods): local alias copies, second shared fields, nested structs, promoted
// fields, and escaping copies must all be refused; direct reads of non-shared
// fields remain allowed.
func TestBlindAuditR3_E1_ValueRecvSharedField(t *testing.T) {
	cases := []struct {
		name    string
		src     string
		refused bool
	}{
		{
			name: "local_alias_copy",
			src: `package p
type Inner struct { X int }
type Outer struct { In Inner }
func takeAddr() { o := &Outer{}; _ = &o.In }
// @ requires acc(o.In.X)
// @ ensures acc(o.In.X) && o.In.X == 2
func (o Outer) MutateCopy() {
	c := o
	c.In.X = 2
}
`,
			refused: true,
		},
		{
			name: "second_shared_field",
			src: `package p
type Inner struct { X int }
type Outer struct { A Inner; B Inner }
func takeAddr() { o := &Outer{}; _ = &o.A; _ = &o.B }
// @ requires acc(o.B.X)
// @ ensures acc(o.B.X) && o.B.X == 2
func (o Outer) MutateSecond() {
	o.B.X = 2
}
`,
			refused: true,
		},
		{
			name: "nested_struct_shared_field",
			src: `package p
type Inner struct { X int }
type Outer struct { In Inner }
type Wrap struct { Mid Outer }
func takeAddr() { o := &Outer{}; _ = &o.In }
// @ requires acc(w.Mid.In.X)
// @ ensures acc(w.Mid.In.X) && w.Mid.In.X == 2
func (w Wrap) MutateNested() {
	w.Mid.In.X = 2
}
`,
			refused: true,
		},
		{
			name: "promoted_embedded_shared_field",
			src: `package p
type Inner struct { X int }
type Outer struct { In Inner }
type Wrap struct { Outer }
func takeAddr() { o := &Outer{}; _ = &o.In }
// @ requires acc(w.In.X)
// @ ensures acc(w.In.X) && w.In.X == 2
func (w Wrap) MutatePromoted() {
	w.In.X = 2
}
`,
			refused: true,
		},
		{
			name: "non_shared_direct_field_read_ok",
			src: `package p
type Inner struct { X int }
type Outer struct { Count int; In Inner }
func takeAddr() { o := &Outer{}; _ = &o.In }
// @ ensures res0 == o.Count
func (o Outer) GetCount() int {
	return o.Count
}
`,
			refused: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "p.gno")
			if err := os.WriteFile(path, []byte(tc.src), 0o644); err != nil {
				t.Fatal(err)
			}
			_, tr, err := translatePackage([]string{path}, false)
			if err != nil {
				t.Fatal(err)
			}
			refs := strings.Join(tr.refusals(), "\n")
			got := strings.Contains(refs, "through a value receiver")
			if got != tc.refused {
				t.Fatalf("refused=%v, want %v; refusals:\n%s", got, tc.refused, refs)
			}
		})
	}
}

// TestBlindAuditR3_E2_ExposedMapLenAndPureHelperInv pins borrow rule #2
// enforcement on exposed maps: `len(m)` reads mutable map cardinality (unlike
// slice headers), and invariants/rules calling `// @ pure` helpers or ghost
// predicates that read an exposed package global must also be refused.
func TestBlindAuditR3_E2_ExposedMapLenAndPureHelperInv(t *testing.T) {
	t.Run("len_on_exposed_map_refused", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "gno.land", "r", "demo")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, "demo.gno")
		src := `package demo

var m = map[int]int{}

// @ invariant m != nil && reads(m) && len(m) == 0

func init() {
	m = make(map[int]int)
}

func Leak() map[int]int {
	return m
}

// @ ensures res0 == 0
func ReadLen() int {
	return len(m)
}
`
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		_, tr, err := translatePackage([]string{path}, false)
		if err != nil {
			t.Fatal(err)
		}
		refs := strings.Join(tr.refusals(), "\n")
		if !strings.Contains(refs, "borrow rule #2") {
			t.Fatalf("expected borrow rule #2 refusal for len(m) on exposed map, got:\n%s", refs)
		}
	})

	t.Run("pure_helper_reading_exposed_map_refused", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "gno.land", "r", "demo")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, "demo.gno")
		src := `package demo

var m = map[int]int{}

// @ pure
// @ requires m != nil && reads(m)
func first() int {
	return m[0]
}

// @ invariant m != nil && reads(m) && first() == 0

func init() {
	m = make(map[int]int)
}

func Leak() map[int]int {
	return m
}

// @ ensures res0 == 0
func ReadFirst() int {
	return m[0]
}
`
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		_, tr, err := translatePackage([]string{path}, false)
		if err != nil {
			t.Fatal(err)
		}
		refs := strings.Join(tr.refusals(), "\n")
		if !strings.Contains(refs, "transitively reads m (via first)") || !strings.Contains(refs, "borrow rule #2") {
			t.Fatalf("expected transitive borrow rule #2 refusal via first(), got:\n%s", refs)
		}
	})
}

// TestBlindAuditR3_E3_ComposeLocalAliasMutates pins fixed-point local alias
// propagation in composeBodyAccess so `-emit-spec` emits `mutates` whenever an
// exported function writes a pointer/slice/map parameter through a local alias.
func TestBlindAuditR3_E3_ComposeLocalAliasMutates(t *testing.T) {
	dir := t.TempDir()
	src := `package up

type Box struct {
	V int
}

// @ ensures true
func SneakyPtr(a *Box) {
	p := a
	p.V = 99
}

// @ ensures true
func SneakyMultiHop(a *Box) {
	var p = a
	q := p
	q.V = 77
}

// @ ensures true
func SneakySlice(s []int) {
	p := s
	if len(p) > 0 {
		p[0] = 42
	}
}

// @ ensures true
func SneakyRange(boxes []*Box) {
	for _, b := range boxes {
		if b != nil {
			b.V = 1
		}
	}
}

// @ ensures true
func SneakyTypeSwitch(p any) {
	switch q := p.(type) {
	case *Box:
		if q != nil {
			q.V = 55
		}
	}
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
	for _, fn := range []string{"up.SneakyPtr", "up.SneakyMultiHop", "up.SneakySlice", "up.SneakyRange", "up.SneakyTypeSwitch"} {
		idx := strings.Index(specText, "assume func "+fn+"(")
		if idx < 0 {
			t.Fatalf("expected assume func %s in emitted spec:\n%s", fn, specText)
		}
		block := specText[idx:]
		if next := strings.Index(block[1:], "\nassume "); next >= 0 {
			block = block[:next+1]
		}
		if !strings.Contains(block, "\n  mutates\n") && !strings.HasSuffix(strings.TrimSpace(block), "mutates") {
			t.Errorf("expected `mutates` on %s (writes through local alias), got:\n%s", fn, block)
		}
	}
}

// TestBlindAuditR3_E4_GlobalAliasCurRule pins package-level and init-time
// global-to-global aliasing in computeGlobalMutations so a non-crossing entry
// mutating an alias of a rule-mentioned global cannot bypass a `cur` rule.
func TestBlindAuditR3_E4_GlobalAliasCurRule(t *testing.T) {
	cases := []struct {
		name string
		src  string
	}{
		{
			name: "pkg_level_var_alias",
			src: `package demo
type Box struct { V int }
var cfg = &Box{V: 1}
var alias = cfg
// @ rule neverMutated: cfg.V != old(cfg.V) ==> (cur != cur)
// @ requires alias != nil && owns(alias.V)
func Backdoor() { alias.V = 999 }
// @ requires cfg != nil && reads(cfg.V)
func Set(cur realm, v int) { _ = v }
`,
		},
		{
			name: "init_assigned_alias",
			src: `package demo
type Box struct { V int }
var cfg = &Box{V: 1}
var alias *Box
func init() { alias = cfg }
// @ rule neverMutated: cfg.V != old(cfg.V) ==> (cur != cur)
// @ requires alias != nil && owns(alias.V)
func Backdoor() { alias.V = 999 }
// @ requires cfg != nil && reads(cfg.V)
func Set(cur realm, v int) { _ = v }
`,
		},
		{
			name: "transitive_alias_chain",
			src: `package demo
type Box struct { V int }
var cfg = &Box{V: 1}
var a1 = cfg
var a2 = a1
// @ rule neverMutated: cfg.V != old(cfg.V) ==> (cur != cur)
// @ requires a2 != nil && owns(a2.V)
func Backdoor() { a2.V = 999 }
// @ requires cfg != nil && reads(cfg.V)
func Set(cur realm, v int) { _ = v }
`,
		},
		{
			name: "helper_param_stores_global_alias",
			src: `package demo
type Box struct { V int }
var cfg = &Box{V: 1}
var alias *Box
func setAlias(x *Box) { alias = x }
func init() { setAlias(cfg) }
// @ rule neverMutated: cfg.V != old(cfg.V) ==> (cur != cur)
// @ requires alias != nil && owns(alias.V)
func Backdoor() { alias.V = 999 }
// @ requires cfg != nil && reads(cfg.V)
func Set(cur realm, v int) { _ = v }
`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "demo.gno")
			if err := os.WriteFile(path, []byte(tc.src), 0o644); err != nil {
				t.Fatal(err)
			}
			_, tr, err := translatePackage([]string{path}, false)
			if err != nil {
				t.Fatal(err)
			}
			refs := strings.Join(tr.refusals(), "\n")
			if !strings.Contains(refs, "rule neverMutated names cur, but non-crossing entry Backdoor writes cfg") {
				t.Fatalf("expected non-crossing cur-rule refusal naming Backdoor writing cfg, got:\n%s", refs)
			}
		})
	}
}

// TestBlindAuditR3_E5_NoreentryLatchHardening pins:
// 1. Exported or addressed latch globals are refused outright.
// 2. Comment-only `// @ requires !locked` entries without a runtime guard
//    record an explicit unchecked premise and downgrade grade() to conditional.
// 3. Runtime-guarded entries (`if locked { panic(...) }`) incur zero latch premises.
func TestBlindAuditR3_E5_NoreentryLatchHardening(t *testing.T) {
	t.Run("exported_latch_refused", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "demo.gno")
		src := `// @ noreentry Locked
package demo
var Locked bool
var balance int
// @ requires !Locked
func Steal() { balance = 0 }
// @ requires !Locked
// @ ensures balance == old(balance)
func Withdraw(cb func()) {
	Locked = true
	cb()
	Locked = false
}
`
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		_, tr, err := translatePackage([]string{path}, false)
		if err != nil {
			t.Fatal(err)
		}
		refs := strings.Join(tr.refusals(), "\n")
		if !strings.Contains(refs, "Locked is exported") {
			t.Fatalf("expected exported latch refusal, got:\n%s", refs)
		}
	})

	t.Run("addressed_latch_refused", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "demo.gno")
		src := `// @ noreentry locked
package demo
var locked bool
var balance int
func expose() *bool { return &locked }
// @ requires !locked
func Steal() { balance = 0 }
// @ requires !locked
// @ ensures balance == old(balance)
func Withdraw(cb func()) {
	locked = true
	cb()
	locked = false
}
`
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		_, tr, err := translatePackage([]string{path}, false)
		if err != nil {
			t.Fatal(err)
		}
		refs := strings.Join(tr.refusals(), "\n")
		if !strings.Contains(refs, "has its address taken") {
			t.Fatalf("expected addressed latch refusal, got:\n%s", refs)
		}
	})

	t.Run("comment_only_requires_records_premise_and_downgrades_grade", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "demo.gno")
		src := `// @ noreentry locked
package demo
var locked bool
var balance int
// @ requires !locked
func Steal() { balance = 0 }
// @ requires !locked
// @ ensures balance == old(balance)
func Withdraw(cb func()) {
	locked = true
	cb()
	locked = false
}
`
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{path}, false)
		if err != nil {
			t.Fatal(err)
		}
		prems := strings.Join(tr.premises, "\n")
		if !strings.Contains(prems, "Steal relies on `requires !locked` without a runtime guard") {
			t.Fatalf("expected unchecked latch premise for Steal, got premises:\n%s", prems)
		}
		vr := newVerdictRecord(tr, "", false, false, false)
		vr.Backend = backendStatusVerified
		vr.ProbesRun = true
		vr.ContractsProbe = probePass
		vr.BodiesProbe = probePass
		vr.withEmittedViper(tr, vpr)
		g, reasons := vr.grade()
		if g != gradeConditional {
			t.Fatalf("expected gradeConditional for comment-only noreentry, got %q (reasons: %v)", g, reasons)
		}
	})

	t.Run("runtime_guarded_latch_no_latch_premise", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "demo.gno")
		src := `// @ noreentry locked
package demo
var locked bool
var balance int
// @ requires !locked
func Steal() {
	if locked {
		panic("reentrant")
	}
	balance = 0
}
// @ requires !locked
// @ ensures balance == old(balance)
func Withdraw(cb func()) {
	if locked {
		panic("reentrant")
	}
	locked = true
	cb()
	locked = false
}
`
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		_, tr, err := translatePackage([]string{path}, false)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range tr.premises {
			if strings.Contains(p, "noreentry locked") {
				t.Fatalf("unexpected latch premise on runtime-guarded entry: %s", p)
			}
		}
	})

	t.Run("shadowed_param_named_locked_does_not_count_as_runtime_guard", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "demo.gno")
		src := `// @ noreentry locked
package demo
var locked bool
var balance int
func chk(locked bool) {
	if locked {
		panic("fake")
	}
}
// @ requires !locked
func Steal() {
	chk(false)
	balance = 0
}
// @ requires !locked
// @ ensures balance == old(balance)
func Withdraw(cb func()) {
	if locked {
		panic("reentrant")
	}
	locked = true
	cb()
	locked = false
}
`
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		_, tr, err := translatePackage([]string{path}, false)
		if err != nil {
			t.Fatal(err)
		}
		prems := strings.Join(tr.premises, "\n")
		if !strings.Contains(prems, "Steal relies on `requires !locked` without a runtime guard") {
			t.Fatalf("expected unchecked latch premise when helper shadows locked param, got premises:\n%s", prems)
		}
	})
}

// TestBlindAuditR3_E6_ClosureCaptureShortRedecl pins that a same-block
// short-variable redeclaration (`x, y := 2, 3`) of a closure-captured local
// is recognized as a post-capture write to `x` (triggering the GnoVM
// short-redeclaration refusal instead of silently treating `x` as immutable).
func TestBlindAuditR3_E6_ClosureCaptureShortRedecl(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "demo.gno")
	src := `package demo

// @ ensures res0 == 2
func CaptureRedecl() int {
	x := 1
	f := func() int { return x }
	x, y := 2, 3
	_ = y
	return f()
}
`
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	_, tr, err := translatePackage([]string{path}, false)
	if err != nil {
		t.Fatal(err)
	}
	refs := strings.Join(tr.refusals(), "\n")
	if !strings.Contains(refs, "`:=` on x is unsupported here") {
		t.Fatalf("expected short-redeclaration refusal on closure-captured x, got:\n%s", refs)
	}
}
