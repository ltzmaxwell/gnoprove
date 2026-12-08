package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestWaveSoundnessMutants is an adversarial soundness guard covering the
// optimizations and features added across Waves 1-6:
//   1. immutableStructField (Wave 6): written, addressed, or whole-overwritten
//      unexported struct fields MUST still be havocked across interface re-entry.
//   2. immutableGlobalSlice (Wave 5): reassigned package-level slices MUST still
//      be havocked across interface re-entry.
//   3. freshPtr / globalShare (Wave 6): aliasing a global *avl.Tree variable
//      with another global MUST disable fresh-only distinctness.
//   4. zero-slice struct field header (Wave 6): omitted slice fields in &S{}
//      have len=cap=0 and MUST reject out-of-bounds reads or len > 0 claims.
//   5. Sidecar -spec + -strict-ai (Waves 1-6): broken unmodified .gno code
//      MUST fail its external .spec.gno postcondition on Silicon.
//
// In -short mode (CI), every case checks the emitted Viper / translator guard
// directly. Without -short, every non-refused mutant is run live on Silicon
// and MUST fail verification (zero false proofs).
func TestWaveSoundnessMutants(t *testing.T) {
	runSiliconMustFail := func(t *testing.T, dir, vpr, wantSubstr string) {
		t.Helper()
		if testing.Short() {
			t.Skip("skipping live Docker Silicon check in -short mode")
		}
		vp := filepath.Join(dir, "mutant.vpr")
		if err := os.WriteFile(vp, []byte(vpr), 0o644); err != nil {
			t.Fatal(err)
		}
		oldNoCache := noCache
		noCache = true
		defer func() { noCache = oldNoCache }()
		res := backendRun(vp, "")
		if res.code == 0 || strings.Contains(res.text, "Silicon found no errors.") {
			t.Fatalf("SOUNDNESS BREACH: broken mutant verified on Silicon!\noutput:\n%s\nvpr:\n%s", res.text, vpr)
		}
		if res.timedOut {
			t.Fatalf("mutant timed out on Silicon:\n%s", res.stderr)
		}
		if wantSubstr != "" && !strings.Contains(res.text, wantSubstr) {
			t.Fatalf("mutant failed for unexpected reason (want %q):\nstdout:\n%s\nstderr:\n%s", wantSubstr, res.text, res.stderr)
		}
	}

	reentryHavocHas := func(vpr, substr string) bool {
		for _, line := range strings.Split(vpr, "\n") {
			if strings.Contains(line, "// a call through an interface can re-enter and change this") &&
				strings.Contains(line, substr) {
				return true
			}
		}
		return false
	}

	t.Run("wave6_written_unexported_field_reentry", func(t *testing.T) {
		dir := t.TempDir()
		src := `package mutant

type Hook interface {
	Ping()
}

type Vault struct {
	limit int
}

// @ requires v != nil && acc(v.limit)
// @ ensures  acc(v.limit)
func (v *Vault) Reset() {
	v.limit = 0
}

// FALSE CLAIM: v.limit is written by Reset(), so cb.Ping() can re-enter and
// change v.limit; claiming v.limit == old(v.limit) MUST fail.
// @ requires v != nil && cb != nil && acc(v.limit)
// @ ensures  acc(v.limit) && v.limit == old(v.limit)
func Check(v *Vault, cb Hook) {
	cb.Ping()
}
`
		p := filepath.Join(dir, "m.gno")
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatalf("translate: %v", err)
		}
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if !reentryHavocHas(vpr, "Vault_limit") {
			t.Fatalf("expected re-entry havoc on written unexported field Vault_limit:\n%s", vpr)
		}
		runSiliconMustFail(t, dir, vpr, "Postcondition")
	})

	t.Run("wave6_addressed_unexported_field_reentry", func(t *testing.T) {
		dir := t.TempDir()
		src := `package mutant

type Hook interface {
	Ping()
}

type Holder struct {
	tag int
}

// @ requires h != nil && acc(h.tag)
// @ ensures  acc(h.tag)
func (h *Holder) Bump() {
	p := &h.tag
	*p = 99
}

// FALSE CLAIM: &h.tag is taken in Bump(), so h.tag is NOT immutable across
// interface re-entry; claiming h.tag == old(h.tag) MUST fail.
// @ requires h != nil && cb != nil && acc(h.tag)
// @ ensures  acc(h.tag) && h.tag == old(h.tag)
func Check(h *Holder, cb Hook) {
	cb.Ping()
}
`
		p := filepath.Join(dir, "m.gno")
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatalf("translate: %v", err)
		}
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if !reentryHavocHas(vpr, "Holder_tag") {
			t.Fatalf("expected re-entry havoc on addressed unexported field Holder_tag:\n%s", vpr)
		}
		runSiliconMustFail(t, dir, vpr, "Postcondition")
	})

	t.Run("wave6_whole_struct_overwrite_reentry", func(t *testing.T) {
		dir := t.TempDir()
		src := `package mutant

type Hook interface {
	Ping()
}

type Box struct {
	secret int
}

// @ requires b != nil && acc(b.secret)
// @ ensures  acc(b.secret)
func (b *Box) Replace() {
	*b = Box{secret: 99}
}

// FALSE CLAIM: *b = Box{...} overwrites b.secret via whole-struct assignment,
// so b.secret MUST be havocked across cb.Ping().
// @ requires b != nil && cb != nil && acc(b.secret)
// @ ensures  acc(b.secret) && b.secret == old(b.secret)
func Check(b *Box, cb Hook) {
	cb.Ping()
}
`
		p := filepath.Join(dir, "m.gno")
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatalf("translate: %v", err)
		}
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if !reentryHavocHas(vpr, "Box_secret") {
			t.Fatalf("expected re-entry havoc on whole-overwritten field Box_secret:\n%s", vpr)
		}
		runSiliconMustFail(t, dir, vpr, "Postcondition")
	})

	t.Run("wave5_written_global_slice_reentry", func(t *testing.T) {
		dir := t.TempDir()
		src := `package mutant

type Hook interface {
	Ping()
}

var items = []int{1, 2, 3}

// @ invariant items != nil && acc(items)

func Reset() {
	items = []int{1}
}

// FALSE CLAIM: items is reassigned by Reset(), so cb.Ping() can re-enter and
// change len(items); claiming len(items) == old(len(items)) MUST fail.
// @ requires cb != nil
// @ ensures  len(items) == old(len(items))
func Check(cb Hook) int {
	n := len(items)
	cb.Ping()
	return n + len(items)
}
`
		p := filepath.Join(dir, "m.gno")
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatalf("translate: %v", err)
		}
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if !reentryHavocHas(vpr, "glob_items") {
			t.Fatalf("expected re-entry havoc on written global slice glob_items:\n%s", vpr)
		}
		runSiliconMustFail(t, dir, vpr, "Postcondition")
	})

	t.Run("wave6_aliased_fresh_tree_global", func(t *testing.T) {
		if os.Getenv("GNOROOT") == "" {
			if r := gnoRoot("."); r != "" {
				t.Setenv("GNOROOT", r)
			}
		}
		dir := t.TempDir()
		src := `package mutant

import "gno.land/p/nt/avl/v0"

// @ use "avl/pkgmap"

var (
	treeA = avl.NewTree()
	treeB = avl.NewTree()
)

func Share() {
	treeB = treeA
}

// FALSE CLAIM: Share() can alias treeB = treeA, so treeA and treeB are NOT
// guaranteed distinct; claiming treeA != treeB MUST fail (or be refused).
// @ ensures !result
func Check() bool {
	return treeA == treeB
}
`
		p := filepath.Join(dir, "m.gno")
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatalf("translate: %v", err)
		}
		if !tr.globalShare["treeB"] {
			t.Fatalf("expected globalShare[treeB] == true when treeB = treeA exists")
		}
		if len(tr.refusals()) > 0 {
			// Refusing an aliased global tree is also sound (fail-closed).
			return
		}
		if strings.Contains(vpr, "globals().glob_treeA != globals().glob_treeB") &&
			strings.Contains(vpr, "requires") {
			// Verify the distinctness clause was NOT assumed in requires for Check.
			for _, line := range strings.Split(vpr, "\n") {
				if strings.Contains(line, "requires") &&
					(strings.Contains(line, "glob_treeA != globals().glob_treeB") ||
						strings.Contains(line, "glob_treeB != globals().glob_treeA")) {
					t.Fatalf("SOUNDNESS BREACH: emitted false distinctness precondition for aliased trees:\n%s", line)
				}
			}
		}
		runSiliconMustFail(t, dir, vpr, "Postcondition")
	})

	t.Run("wave6_zero_slice_field_oob", func(t *testing.T) {
		dir := t.TempDir()
		src := `package mutant

type Bag struct {
	xs []int
}

// FALSE CLAIM: omitted slice field xs has len 0, so reading b.xs[0] is OOB
// and MUST fail verification.
func BadRead() int {
	b := &Bag{}
	return b.xs[0]
}
`
		p := filepath.Join(dir, "m.gno")
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatalf("translate: %v", err)
		}
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if !strings.Contains(vpr, ".slice_len := 0") {
			t.Fatalf("expected zero slice_len initialization for omitted slice field:\n%s", vpr)
		}
		runSiliconMustFail(t, dir, vpr, "might fail")
	})

	t.Run("wave1_6_sidecar_spec_catches_bug", func(t *testing.T) {
		dir := t.TempDir()
		// Clean unmodified .gno source (zero // @ comments) with a conservation bug:
		// Transfer credits `to` without debiting `from`.
		code := `package ledger

var balA int64 = 100
var balB int64 = 0

func Transfer(amt int64) {
	if amt <= 0 || amt > balA {
		panic("bad amt")
	}
	// BUG: forgot balA -= amt
	balB += amt
}
`
		spec := `package ledger

// @ invariant balA >= 0 && balB >= 0

// @ ensures balA + balB == old(balA) + old(balB)
func Transfer(amt int64)
`
		codePath := filepath.Join(dir, "ledger.gno")
		specPath := filepath.Join(dir, "ledger.spec.gno")
		if err := os.WriteFile(codePath, []byte(code), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(specPath, []byte(spec), 0o644); err != nil {
			t.Fatal(err)
		}
		origSpec := sidecarSpecFlag
		sidecarSpecFlag = specPath
		defer func() { sidecarSpecFlag = origSpec }()

		vpr, tr, err := translatePackage([]string{codePath}, false)
		if err != nil {
			t.Fatalf("translate: %v", err)
		}
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if !strings.Contains(vpr, "globals().glob_balA + globals().glob_balB == old(globals().glob_balA) + old(globals().glob_balB)") {
			t.Fatalf("expected sidecar conservation postcondition in Viper:\n%s", vpr)
		}
		runSiliconMustFail(t, dir, vpr, "Postcondition")
	})
}
