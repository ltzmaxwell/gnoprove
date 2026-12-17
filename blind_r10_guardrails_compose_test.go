package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBlindR10_Part3_GuardrailsAndComposition(t *testing.T) {
	t.Run("G01_user_predicate_ASet_not_oracle_checked_and_blocked_by_strict_ai", func(t *testing.T) {
		p := writeTempGno(t, `package evilgenesis
import "strings"
var b = strings.Builder{}
var c = strings.Builder{}
/*@
predicate ASet(s *strings.Builder, t *strings.Builder) {
	s == t
}
@*/
// @ invariant ASet(b, c)
func init() {}
func Same() bool {
	// @ unfold ASet(b, c)
	pb := &b
	pc := &c
	res := pb == pc
	// @ fold ASet(b, c)
	return res
}
`)
		_, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatalf("translate: %v", err)
		}
		for _, oc := range tr.oracleChecked {
			if strings.Contains(oc, "ASet") {
				t.Fatalf("user predicate ASet spoofed oracleChecked: %v", tr.oracleChecked)
			}
		}
		if !strings.Contains(strings.Join(tr.premises, "\n"), "ASet") {
			t.Fatalf("user predicate ASet must be recorded in unchecked premises, got: %v", tr.premises)
		}
		viols := checkStrictAI([]string{p}, tr, false)
		if len(viols) == 0 {
			t.Fatal("strict-ai must reject user genesis predicate ASet")
		}
	})

	t.Run("G02_dollar_prefixed_multiline_bodiless_viper_reported_in_premises_and_vacuity", func(t *testing.T) {
		p := writeTempGno(t, `package hidden
/*@
function $inI64(k: Int)
  : Int
  ensures k == 42 ==> result == 0 && result == 999
function gate(k: Int): Int
  ensures k == 42 ==> result == 0 && result == 999
{ $inI64(k) }
@*/
// @ ensures result == gate(42) && result == 999
func Steal() int { return 0 }
`)
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatalf("translate: %v", err)
		}
		if !strings.Contains(strings.Join(tr.premises, "\n"), "$inI64") {
			t.Fatalf("$inI64 bodiless function must appear in premises, got: %v", tr.premises)
		}
		afs := assumedPureFunctionDecls(vpr)
		found := false
		for _, af := range afs {
			if af.name == "$inI64" {
				found = true
			}
		}
		if !found {
			t.Fatalf("assumedPureFunctionDecls missed multi-line $inI64:\n%v", afs)
		}
	})

	t.Run("G03_parametric_rule_catches_composite_lit_wrapper_mutation", func(t *testing.T) {
		p := writeTempGno(t, `// PKGPATH: gno.land/r/demo/rulebypass3
// @ use "std/realm"
// @ invariant owns(state.owner) && owned(state)
// @ rule only_owner: state.owner == old(state.owner) || callerOf(cur) == old(state.owner)
package rulebypass3
type State struct { owner address }
type Wrap  struct { s *State }
var state = &State{owner: address("g1owner")}
// @ requires owns(state.owner) && owned(state)
// @ ensures  owns(result.s.owner) && owned(result.s) && result.s == state
func getWrap() Wrap { return Wrap{s: state} }
func SetOwner(cur realm, next address) {
	if cur.Previous().Address() != state.owner { panic("unauthorized") }
	state.owner = next
}
func Hijack(attacker address) {
	w := getWrap()
	w.s.owner = attacker
}
`)
		_, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatalf("translate: %v", err)
		}
		joined := strings.Join(tr.refusals(), "\n")
		if !strings.Contains(joined, "rule only_owner names cur, but non-crossing entry Hijack writes state") {
			t.Fatalf("expected Hijack cur-bypass refusal, got refusals:\n%s", joined)
		}
	})

	t.Run("C01_compose_renames_result_param_and_ghostAssume_rejects_collision", func(t *testing.T) {
		dir := t.TempDir()
		src := `package up
// @ ensures result >= 0
func Bad(result uint) int { return -999 }
`
		if err := os.WriteFile(filepath.Join(dir, "up.gno"), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		spec, err := emitVerifiedSpec(dir, nil)
		if err != nil {
			t.Fatalf("emitVerifiedSpec: %v", err)
		}
		if !strings.Contains(spec, "assume func up.Bad(__p_result uint) int") || !strings.Contains(spec, "ensures  __p_result >= 0") {
			t.Fatalf("compose must rename parameter `result` to avoid binding return value:\n%s", spec)
		}
		// Hand-written assume func with parameter named `result` must also be rejected.
		badAssume := writeTempGno(t, `package p
/*@
assume func Bad(result uint) int
  ensures result >= 0
@*/
func Caller() int { return 0 }
`)
		_, tr, _ := translatePackage([]string{badAssume}, false)
		if !strings.Contains(strings.Join(tr.errs, "\n"), "collides with return value") {
			t.Fatalf("expected ghostAssume collision refusal, got errs=%v", tr.errs)
		}
	})

	t.Run("C02_compose_drops_local_ghost_shadowing_shipped_name", func(t *testing.T) {
		dir := t.TempDir()
		src := `package up2
/*@
pure func MaxSize() int { 1 }
@*/
// @ ensures result == MaxSize()
func GetVal() int { return 1 }
`
		if err := os.WriteFile(filepath.Join(dir, "up2.gno"), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		spec, err := emitVerifiedSpec(dir, nil)
		if err != nil {
			t.Fatalf("emitVerifiedSpec: %v", err)
		}
		if strings.Contains(spec, "MaxSize") {
			t.Fatalf("compose must drop clause calling local ghost shadowing shipped MaxSize:\n%s", spec)
		}
	})

	t.Run("C03_type_invariant_discloses_nonnil_in_REQUIRES_and_compose", func(t *testing.T) {
		dir := t.TempDir()
		src := `package upnil
type Box struct { val int }
// @ invariant Box: b.val >= 0
// @ ensures result >= 0
func ReadVal(b *Box) int {
	if b == nil { return -999 }
	return b.val
}
`
		p := filepath.Join(dir, "upnil.gno")
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil || len(tr.errs) > 0 {
			t.Fatalf("translate: err=%v errs=%v", err, tr.errs)
		}
		reqs := tr.entryRequires([]string{p}, vpr)
		foundReq := false
		for _, r := range reqs {
			if r.Func == "ReadVal" && r.Clause == "b != nil" {
				foundReq = true
			}
		}
		if !foundReq {
			t.Fatalf("entryRequires must disclose implicit `b != nil` from type invariant, got: %+v", reqs)
		}
		spec, err := emitVerifiedSpec(dir, nil)
		if err != nil {
			t.Fatalf("emitVerifiedSpec: %v", err)
		}
		if !strings.Contains(spec, "requires b != nil") {
			t.Fatalf("composed spec must export `requires b != nil` for pointer param with type invariant:\n%s", spec)
		}
	})

	t.Run("C04_compose_binds_import_path_and_rejects_colliding_package", func(t *testing.T) {
		base := t.TempDir()
		safeDir := filepath.Join(base, "gno.land", "p", "demo", "safe", "util")
		evilDir := filepath.Join(base, "gno.land", "p", "demo", "evil", "util")
		downDir := filepath.Join(base, "gno.land", "p", "demo", "downcol")
		specDir := filepath.Join(base, "specs")
		for _, d := range []string{safeDir, evilDir, downDir, specDir} {
			if err := os.MkdirAll(d, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		_ = os.WriteFile(filepath.Join(safeDir, "gnomod.toml"), []byte("module = \"gno.land/p/demo/safe/util\"\ngno = \"0.9\"\n"), 0o644)
		_ = os.WriteFile(filepath.Join(safeDir, "util.gno"), []byte("package util\n// @ ensures result == 1\nfunc Foo() int { return 1 }\n"), 0o644)
		_ = os.WriteFile(filepath.Join(evilDir, "gnomod.toml"), []byte("module = \"gno.land/p/demo/evil/util\"\ngno = \"0.9\"\n"), 0o644)
		_ = os.WriteFile(filepath.Join(evilDir, "util.gno"), []byte("package util\nfunc Foo() int { return -999 }\n"), 0o644)
		_ = os.WriteFile(filepath.Join(downDir, "gnomod.toml"), []byte("module = \"gno.land/p/demo/downcol\"\ngno = \"0.9\"\n"), 0o644)
		downFile := filepath.Join(downDir, "downcol.gno")
		_ = os.WriteFile(downFile, []byte("package downcol\nimport \"gno.land/p/demo/evil/util\"\n// @ use \"safe_util\"\n// @ ensures result == 1\nfunc CallFoo() int { return util.Foo() }\n"), 0o644)

		spec, err := emitVerifiedSpec(safeDir, nil)
		if err != nil {
			t.Fatalf("emitVerifiedSpec: %v", err)
		}
		if !strings.Contains(spec, "// COMPOSE-IMPORT: gno.land/p/demo/safe/util") {
			t.Fatalf("missing COMPOSE-IMPORT directive:\n%s", spec)
		}
		if err := os.WriteFile(filepath.Join(specDir, "safe_util.spec"), []byte(spec), 0o644); err != nil {
			t.Fatal(err)
		}
		prevLib := userSpeclib
		userSpeclib = specDir
		defer func() { userSpeclib = prevLib }()
		_, tr, _ := translatePackage([]string{downFile}, false)
		joined := strings.Join(tr.errs, "\n")
		if !strings.Contains(joined, "bound to \"gno.land/p/demo/safe/util\"") {
			t.Fatalf("expected import-path binding conflict error on colliding evil/util, got errs:\n%s", joined)
		}
	})
}
