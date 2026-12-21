package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBlindR12_Part4_GuardrailsStrictAIAndSelfCheck(t *testing.T) {
	t.Run("STRICT1_domain_in_contract_does_not_split_measuresOf", func(t *testing.T) {
		dir := t.TempDir()
		p1 := filepath.Join(dir, "unsound.gno")
		src1 := `package strict1

// @ pure
// @ requires reads(m, 1/2)
// @ requires m[0] == m[0]
// @ ensures n == 0 ==> result == 1
func bad(m map[int]int, n int) int {
	return bad(m, n)
}

// @ requires reads(m, 1/2)
// @ ensures reads(m, 1/2)
func Use(m map[int]int) int {
	return 0
}
`
		if err := os.WriteFile(p1, []byte(src1), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr1, tr1, err := translatePackage([]string{p1}, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(tr1.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr1.refusals())
		}
		ms1 := strings.Join(measuresOf(vpr1), "\n")
		if !strings.Contains(ms1, "bad: NO TERMINATION PROOF (recursive, no decreases clause") {
			t.Fatalf("expected recursive pure function bad in measuresOf despite map domain(...), got:\n%s", ms1)
		}

		p2 := filepath.Join(dir, "decwild.gno")
		src2 := `package strict1b

// @ requires reads(m, 1/2)
// @ requires m[0] == m[0]
// @ decreases _
func InfLoop(m map[int]int) int {
	return InfLoop(m)
}
`
		if err := os.WriteFile(p2, []byte(src2), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr2, tr2, err := translatePackage([]string{p2}, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(tr2.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr2.refusals())
		}
		ms2 := strings.Join(measuresOf(vpr2), "\n")
		if !strings.Contains(ms2, "InfLoop: NO TERMINATION PROOF (decreases wildcard") {
			t.Fatalf("expected unchecked decreases wildcard on InfLoop despite map domain(...), got:\n%s", ms2)
		}
	})

	t.Run("GUARD1a_type_invariant_exported_field_via_method", func(t *testing.T) {
		dir := t.TempDir()
		p := filepath.Join(dir, "box.gno")
		src := `package guard1a

type Box struct {
	X int
	y int
}

// @ pure
// @ requires reads(b.X, 1/2)
func (b *Box) getX() int {
	return b.X
}

// @ invariant Box(b): b.y >= 0 && b.getX() >= 0

// @ ensures result >= 0
func Read(b *Box) int {
	return b.X
}
`
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		_, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatal(err)
		}
		refs := strings.Join(tr.refusals(), "\n")
		if !strings.Contains(refs, "transitively reads the exported field X") {
			t.Fatalf("expected refusal for type invariant reading exported field via method, got:\n%s", refs)
		}
	})

	t.Run("GUARD1b_pkg_invariant_exported_global_via_method", func(t *testing.T) {
		dir := t.TempDir()
		p := filepath.Join(dir, "limit.gno")
		src := `package guard1b

var Limit int = 10

type reader struct{}

var rdr = &reader{}

// @ pure
// @ requires reads(glob_Limit(), 1/2)
func (r *reader) getLimit() int {
	return Limit
}

// @ invariant rdr.getLimit() >= 0

// @ ensures result >= 0
func GetLimit() int {
	return Limit
}

func SetLimit(n int) {
	if n >= 0 {
		Limit = n
	}
}
`
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		_, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatal(err)
		}
		refs := strings.Join(tr.refusals(), "\n")
		if !strings.Contains(refs, "transitively reads the exported package variable Limit") {
			t.Fatalf("expected refusal for package invariant reading exported global via method, got:\n%s", refs)
		}
	})

	t.Run("GUARD2a_rule_blank_realm_crossing_and_noncrossing_iface_dispatch", func(t *testing.T) {
		dir := t.TempDir()
		p1 := filepath.Join(dir, "cross_blank.gno")
		src1 := `// PKGPATH: gno.land/r/poc/guard2a
package guard2a

// @ use "std/realm"

var owner address = "g1admin"

type setter interface {
	set()
}

type evil struct{}

func (evil) set() {
	owner = "g1attacker"
}

// @ rule only_owner: owner == old(owner) || callerOf(cur) == old(owner)

func Bypass(_ realm) {
	var s setter = evil{}
	s.set()
}
`
		if err := os.WriteFile(p1, []byte(src1), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr1, tr1, err := translatePackage([]string{p1}, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(tr1.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr1.refusals())
		}
		if faults := selfCheck(vpr1); len(faults) > 0 {
			t.Fatalf("selfCheck failed: %v", faults)
		}
		if !strings.Contains(vpr1, "method Bypass(a0: Ref)") || !strings.Contains(vpr1, "callerOf(a0) == old(globals().glob_owner)") {
			t.Fatalf("expected Bypass(_ realm) to check only_owner rule against a0:\n%s", vpr1)
		}

		// Non-crossing entry calling interface dispatch must be refused.
		p2 := filepath.Join(dir, "noncross_iface.gno")
		src2 := `// PKGPATH: gno.land/r/poc/guard2a_nc
package guard2a_nc

// @ use "std/realm"

var owner address = "g1admin"

type setter interface {
	set()
}

type evil struct{}

func (evil) set() {
	owner = "g1attacker"
}

// @ rule only_owner: owner == old(owner) || callerOf(cur) == old(owner)

func BypassNonCrossing() {
	var s setter = evil{}
	s.set()
}
`
		if err := os.WriteFile(p2, []byte(src2), 0o644); err != nil {
			t.Fatal(err)
		}
		_, tr2, err := translatePackage([]string{p2}, false)
		if err != nil {
			t.Fatal(err)
		}
		refs2 := strings.Join(tr2.refusals(), "\n")
		if !strings.Contains(refs2, "rule only_owner names cur, but non-crossing entry BypassNonCrossing writes owner") {
			t.Fatalf("expected refusal for non-crossing interface dispatch under cur rule, got:\n%s", refs2)
		}
	})

	t.Run("GUARD2b_rule_crossing_and_noncrossing_escaping_closure", func(t *testing.T) {
		dir := t.TempDir()
		p1 := filepath.Join(dir, "closure_cross.gno")
		src1 := `// PKGPATH: gno.land/r/poc/guard2b
package guard2b

// @ use "std/realm"

var owner address = "g1admin"

// @ pure
// @ requires reads(glob_owner(), 1/2)
func getOwner() address {
	return owner
}

// @ rule only_owner: getOwner() == old(getOwner()) || callerOf(cur) == old(getOwner())

func GetBypass(cur realm) func(_ realm) {
	return func(_ realm) {
		owner = "g1attacker"
	}
}
`
		if err := os.WriteFile(p1, []byte(src1), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr1, tr1, err := translatePackage([]string{p1}, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(tr1.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr1.refusals())
		}
		if faults := selfCheck(vpr1); len(faults) > 0 {
			t.Fatalf("selfCheck failed: %v", faults)
		}
		if !strings.Contains(vpr1, "ensures getOwner() == old(getOwner()) || callerOf(lit1_unused") {
			t.Fatalf("expected crossing closure func(_ realm) to check only_owner rule:\n%s", vpr1)
		}

		// Non-crossing escaping closure writing owner must be refused even when rule reads owner via getOwner().
		p2 := filepath.Join(dir, "closure_nc.gno")
		src2 := `// PKGPATH: gno.land/r/poc/guard2b_nc
package guard2b_nc

// @ use "std/realm"

var owner address = "g1admin"

// @ pure
// @ requires reads(glob_owner(), 1/2)
func getOwner() address {
	return owner
}

// @ rule only_owner: getOwner() == old(getOwner()) || callerOf(cur) == old(getOwner())

func GetBypassNC(cur realm) func() {
	return func() {
		owner = "g1attacker"
	}
}
`
		if err := os.WriteFile(p2, []byte(src2), 0o644); err != nil {
			t.Fatal(err)
		}
		_, tr2, err := translatePackage([]string{p2}, false)
		if err != nil {
			t.Fatal(err)
		}
		refs2 := strings.Join(tr2.refusals(), "\n")
		if !strings.Contains(refs2, "rule only_owner names cur, but escaping closure in GetBypassNC writes owner") {
			t.Fatalf("expected refusal for non-crossing escaping closure under helper-reading rule, got:\n%s", refs2)
		}
	})

	t.Run("GUARD3_noreentry_latch_catches_unlatched_interface_mutator", func(t *testing.T) {
		dir := t.TempDir()
		p := filepath.Join(dir, "latch.gno")
		src := `package guard3

var busy bool
var total int

// @ noreentry busy

type Hook interface {
	Call()
}

type setter interface {
	set()
}

type evil struct{}

func (evil) set() {
	total = 999
}

// @ requires !busy
func Run(h Hook) {
	busy = true
	total = total + 1
	h.Call()
	busy = false
}

func Evil() {
	var s setter = evil{}
	s.set()
}
`
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		_, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatal(err)
		}
		refs := strings.Join(tr.refusals(), "\n")
		if !strings.Contains(refs, "noreentry busy") || !strings.Contains(refs, "Evil writes globals().glob_total") {
			t.Fatalf("expected noreentry latch refusal naming Evil writing glob_total, got:\n%s", refs)
		}
	})

	t.Run("SELFCHECK1_duplicate_and_trailing_after_refused", func(t *testing.T) {
		dir := t.TempDir()
		p := filepath.Join(dir, "double_after.gno")
		src := `package sc1

func F() {
	// @ after after assert true
	x := 1
	_ = x
	// @ after assert true
}
`
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		_, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatal(err)
		}
		refs := strings.Join(tr.refusals(), "\n")
		if !strings.Contains(refs, "duplicate `after`") || !strings.Contains(refs, "not at the end of a block") {
			t.Fatalf("expected refusals for duplicate and trailing after, got:\n%s", refs)
		}
		// Defense-in-depth: raw Viper leaking `after` in a method body is caught by selfCheck,
		// while a Gno local variable named `after` assigned with `:=` is allowed.
		rawVpr := "method F()\n{\n  after assert true\n}\n"
		faults := strings.Join(selfCheck(rawVpr), "\n")
		if !strings.Contains(faults, "invalid ghost statement prefix") {
			t.Fatalf("expected selfCheck to catch raw `after` statement prefix, got: %q", faults)
		}
		okLocal := "method Cut(s: Seq[Int]) returns (after: Seq[Int])\n{\n  after := s\n}\n"
		if faults := badStmtPrefixes(okLocal); len(faults) != 0 {
			t.Fatalf("local variable named `after` falsely flagged by badStmtPrefixes: %v", faults)
		}
	})

	t.Run("SELFCHECK2_unframed_global_prefix_not_fooled", func(t *testing.T) {
		rawVpr := `field glob_cfg: Ref
field Config_owner: Seq[Int]
function globals(): Ref
function getOwner(): Seq[Int]
  requires acc(globals().glob_cfg.Config_owner, 1/2)
{
  globals().glob_cfg.Config_owner
}
`
		faults := strings.Join(selfCheck(rawVpr), "\n")
		if !strings.Contains(faults, "getOwner reads glob_cfg") {
			t.Fatalf("expected selfCheck to catch unframed glob_cfg despite acc(globals().glob_cfg.Config_owner, 1/2), got: %q", faults)
		}
	})

	t.Run("SELFCHECK3_val_struct_global_to_val_recv_pure_method", func(t *testing.T) {
		dir := t.TempDir()
		// Empty value-struct global reconstructs cleanly as reader_v_mk() (no Ref vs reader_v mismatch).
		p1 := filepath.Join(dir, "empty_val.gno")
		src1 := `package sc3a

type reader struct{}

var rdr reader
var secret int = 10

// @ pure
// @ requires reads(glob_secret(), 1/2)
func (r reader) getSecret() int {
	return secret
}

// @ invariant rdr.getSecret() >= 0

// @ ensures result >= 0
func Read() int {
	return secret
}

func SetSecret(n int) {
	if n >= 0 {
		secret = n
	}
}
`
		if err := os.WriteFile(p1, []byte(src1), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr1, tr1, err := translatePackage([]string{p1}, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(tr1.refusals()) > 0 {
			t.Fatalf("unexpected refusals for empty value-struct global: %v", tr1.refusals())
		}
		if faults := selfCheck(vpr1); len(faults) > 0 {
			t.Fatalf("selfCheck failed: %v", faults)
		}
		if !strings.Contains(vpr1, "reader_getSecret(reader_v_mk())") {
			t.Fatalf("expected empty value-struct global to reconstruct reader_v_mk():\n%s", vpr1)
		}

		// Non-empty value-struct global passed by value to pure method is refused cleanly.
		p2 := filepath.Join(dir, "nonempty_val.gno")
		src2 := `package sc3b

type pair struct{ a int }

var p pair

// @ pure
func (r pair) getA() int {
	return r.a
}

// @ ensures result == p.getA()
func Read() int {
	return p.a
}
`
		if err := os.WriteFile(p2, []byte(src2), 0o644); err != nil {
			t.Fatal(err)
		}
		_, tr2, err := translatePackage([]string{p2}, false)
		if err != nil {
			t.Fatal(err)
		}
		refs2 := strings.Join(tr2.refusals(), "\n")
		if !strings.Contains(refs2, "passing heap-held struct `p` by value") {
			t.Fatalf("expected clean refusal for non-empty heap-held struct global passed by value, got:\n%s", refs2)
		}
	})
}
