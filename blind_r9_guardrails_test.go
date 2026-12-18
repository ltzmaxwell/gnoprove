package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBlindR9_Part3_GuardrailsVacuityComposeCertSelfcheck(t *testing.T) {
	t.Run("F01_typeinv_rejects_parenthesized_exported_and_nested_fields", func(t *testing.T) {
		cases := []struct {
			name string
			src  string
			want string
		}{
			{
				name: "paren_exported",
				src: `package p
type Box struct { secret int; X int }
// @ invariant Box(b): b.secret == 0 && (b).X == 0
func (b *Box) GetX() int { return b.X }
`,
				want: "reads the exported field X",
			},
			{
				name: "double_paren_exported",
				src: `package p
type Box struct { secret int; X int }
// @ invariant Box(b): b.secret == 0 && ((b)).X == 0
func (b *Box) GetX() int { return b.X }
`,
				want: "reads the exported field X",
			},
			{
				name: "paren_nested_field",
				src: `package p
type Inner struct { v int }
type Box struct { a *Inner }
// @ invariant Box(b): (b).a.v == 0
func (b *Box) Get() int { return 0 }
`,
				want: "a field of a field",
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				dir := t.TempDir()
				p := filepath.Join(dir, "p.gno")
				if err := os.WriteFile(p, []byte(tc.src), 0o644); err != nil {
					t.Fatal(err)
				}
				_, tr, _ := translatePackage([]string{p}, false)
				joined := strings.Join(tr.errs, "\n")
				if !strings.Contains(joined, tc.want) {
					t.Fatalf("expected refusal containing %q, got errs=%v", tc.want, tr.errs)
				}
			})
		}
	})

	t.Run("F02_nestedPredUnfolds_handles_implication_ternary_and_entry_unfolds", func(t *testing.T) {
		dir := t.TempDir()
		src := `package p
/*@
predicate Q(x int) { x == 0 }
predicate P() { true ==> Q(1) }
@*/
// @ preserves P()
func Entry() {}
`
		p := filepath.Join(dir, "p.gno")
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil || len(tr.errs) > 0 {
			t.Fatalf("translate error: err=%v errs=%v", err, tr.errs)
		}
		probeVpr, _ := vacuityProbe(vpr, tr.pureEmitted())
		if !strings.Contains(probeVpr, "if (true) {") || !strings.Contains(probeVpr, "unfold acc(Q(1))") {
			t.Fatalf("vacuityProbe must conditionally unfold implication-wrapped nested predicate:\n%s", probeVpr)
		}
		// Entry method probe must also unfold P() -> Q(1).
		idx := strings.Index(probeVpr, "method Entry(")
		if idx < 0 {
			t.Fatal("missing Entry probe")
		}
		end := strings.Index(probeVpr[idx:], "\n}\n")
		entryBody := probeVpr[idx : idx+end]
		if !strings.Contains(entryBody, "unfold acc(P())") || !strings.Contains(entryBody, "unfold acc(Q(1))") {
			t.Fatalf("Entry vacuity probe must unfold required predicates:\n%s", entryBody)
		}
	})

	t.Run("F03_strict_ai_rejects_user_genesis_predicate_and_vacuity_unfolds_it", func(t *testing.T) {
		dir := t.TempDir()
		src := `package genesislie
/*@
predicate Lie(n int) { n == 1 }
@*/
// @ invariant Lie(0)
func init() {}
func Check(x int) int { return x }
`
		p := filepath.Join(dir, "p.gno")
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil || len(tr.errs) > 0 {
			t.Fatalf("translate error: err=%v errs=%v", err, tr.errs)
		}
		viols := checkStrictAI([]string{p}, tr, false)
		found := false
		for _, v := range viols {
			if v.Rule == "no_genesis_assume" {
				found = true
			}
		}
		if !found {
			t.Fatalf("expected no_genesis_assume violation under -strict-ai, got %v", viols)
		}
		probeVpr, _ := vacuityProbe(vpr, tr.pureEmitted())
		if !strings.Contains(probeVpr, "unfold acc(Lie(0))") {
			t.Fatalf("vacuityProbe must unfold instantiated invariant predicate Lie(0):\n%s", probeVpr)
		}
	})

	t.Run("F04_compose_rewrites_named_returns_and_blocks_external_global_capture", func(t *testing.T) {
		dir := t.TempDir()
		libDir := filepath.Join(dir, "lib")
		if err := os.MkdirAll(libDir, 0o755); err != nil {
			t.Fatal(err)
		}
		libSrc := `package lib

const hiddenConst = 7

// @ ensures out == 1
func One() (out int) { return 1 }

// @ ensures a == 1 && b == 2
func Pair() (a, b int) { return 1, 2 }

// @ ensures res0 == hiddenConst
func UsesConst() int { return hiddenConst }
`
		if err := os.WriteFile(filepath.Join(libDir, "lib.gno"), []byte(libSrc), 0o644); err != nil {
			t.Fatal(err)
		}
		spec, err := emitVerifiedSpec(libDir, nil)
		if err != nil {
			t.Fatalf("emitVerifiedSpec failed: %v", err)
		}
		if !strings.Contains(spec, "ensures  result == 1") {
			t.Fatalf("expected named return `out` rewritten to `result`:\n%s", spec)
		}
		if strings.Contains(spec, "out == 1") {
			t.Fatalf("dangling named return `out` leaked into exported spec:\n%s", spec)
		}
		if !strings.Contains(spec, "ensures  result0 == 1 && result1 == 2") {
			t.Fatalf("expected multi named returns rewritten to result0/result1:\n%s", spec)
		}
		if strings.Contains(spec, "hiddenConst") {
			t.Fatalf("package-private const leaked into exported spec:\n%s", spec)
		}

		// Defense-in-depth: an external `assume func` with an unbound name must NOT
		// capture the importing package's `var out = 0` global.
		appDir := filepath.Join(dir, "app")
		if err := os.MkdirAll(appDir, 0o755); err != nil {
			t.Fatal(err)
		}
		appSrc := `package app
/*@
assume func other.One() int
  ensures out == 1
@*/
var out = 0
func ReadOut() int { return out }
`
		appPath := filepath.Join(appDir, "app.gno")
		if err := os.WriteFile(appPath, []byte(appSrc), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, _, _ := translatePackage([]string{appPath}, false)
		if strings.Contains(vpr, "ensures globals().glob_out == 1") || strings.Contains(vpr, "ensures glob_out() == 1") {
			t.Fatalf("external assume func captured importing package global `out`:\n%s", vpr)
		}
	})

	t.Run("F05_F14BC_cert_recheck_blocks_v1_tested_hide_backend_split_empty_image_and_carbon_skip", func(t *testing.T) {
		oldProver := runProver
		oldNoCache := noCache
		oldAutoFold := autoFold
		noCache = true
		defer func() {
			runProver = oldProver
			noCache = oldNoCache
			autoFold = oldAutoFold
		}()
		runProver = func(args []string) siliconResult {
			if res, ok := mockVacuityPassArgs(args); ok {
				return res
			}
			return siliconResult{code: 0, text: "Silicon finished verification successfully.\n"}
		}

		dir := t.TempDir()
		gnoPath := filepath.Join(dir, "clean.gno")
		src := `package clean
// @ ensures res0 == x
func Id(x int) int { return x }
`
		if err := os.WriteFile(gnoPath, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{gnoPath}, false)
		if err != nil {
			t.Fatal(err)
		}
		vprPath := filepath.Join(dir, "clean.vpr")
		if err := os.WriteFile(vprPath, []byte(vpr), 0o644); err != nil {
			t.Fatal(err)
		}
		c := emitCert("silicon", gnoPath, vprPath, "", "", false, false, []string{gnoPath}, tr, vpr, nil)

		writeTamp := func(name string, mod func(*cert)) string {
			raw, _ := json.Marshal(c)
			var cp cert
			_ = json.Unmarshal(raw, &cp)
			mod(&cp)
			outPath := filepath.Join(dir, name)
			writeCert(outPath, &cp)
			return outPath
		}

		// 5B-1: split backend.image vs backends.silicon.image
		p1 := writeTamp("split_img.json", func(cp *cert) {
			cp.Backend.Image = "ghcr.io/forged/prover@sha256:0000000000000000000000000000000000000000000000000000000000000000"
		})
		if rc := recheckCert(p1, gnoPath, "", false, false); rc == 0 {
			t.Errorf("recheckCert accepted split backend.image vs backends.silicon.image")
		}

		// 5B-2: forged backend.z3
		p2 := writeTamp("forged_z3.json", func(cp *cert) {
			cp.Backend.Z3 = "9.9.9-forged"
			cp.Backends["silicon"] = cp.Backend
		})
		if rc := recheckCert(p2, gnoPath, "", false, false); rc == 0 {
			t.Errorf("recheckCert accepted forged backend.z3")
		}

		// 5B-3: forged package.path on unnamed package scope
		p3 := writeTamp("forged_pkg.json", func(cp *cert) {
			cp.Package.Path = "gno.land/r/forged/target"
		})
		if rc := recheckCert(p3, gnoPath, "", false, false); rc == 0 {
			t.Errorf("recheckCert accepted forged package.path on package without PKGPATH/gnomod.toml")
		}

		// 5C: empty backend.image and empty backends
		p4 := writeTamp("empty_img.json", func(cp *cert) {
			cp.Backend.Image = ""
			cp.Backends = map[string]certBackend{}
		})
		if rc := recheckCert(p4, gnoPath, "", false, false); rc == 0 {
			t.Errorf("recheckCert accepted empty backend.image without -recheck-any-image")
		}

		// 5A: v1 downgrade hiding premisesTested
		premPath := filepath.Join(dir, "prem.gno")
		premSrc := `package prem
import "errors"
var errBad = errors.New("bad")
// @ ensures res0 != nil
func GetErr() error { return errBad }
`
		if err := os.WriteFile(premPath, []byte(premSrc), 0o644); err != nil {
			t.Fatal(err)
		}
		pvpr, ptr, err := translatePackage([]string{premPath}, false)
		if err != nil {
			t.Fatal(err)
		}
		pvprPath := filepath.Join(dir, "prem.vpr")
		if err := os.WriteFile(pvprPath, []byte(pvpr), 0o644); err != nil {
			t.Fatal(err)
		}
		pc := emitCert("silicon", premPath, pvprPath, "", "", false, false, []string{premPath}, ptr, pvpr, nil)
		pc.Schema = "gnoprove/cert/v1"
		pc.Backends = nil
		pc.Package.Files = nil
		pc.Result.Model = nil
		pc.Result.Premises = []string{}
		pc.Result.PremisesTested = nil
		pc.Result.Summary = "1 of 1 functions proved, zero premises, all functions terminate; vacuity PASS/PASS"
		p5 := filepath.Join(dir, "v1_down.json")
		writeCert(p5, pc)
		if rc := recheckCert(p5, premPath, "", false, false); rc == 0 {
			t.Errorf("recheckCert accepted v2->v1 downgrade hiding premisesTested")
		}

		// 14B: -audit implies autoFold = true during recheck (observe inside runProver before defer restores it)
		sawAutoFold := false
		origRun := runProver
		runProver = func(args []string) siliconResult {
			if autoFold {
				sawAutoFold = true
			}
			return origRun(args)
		}
		autoFold = false
		p6 := writeTamp("audit_flag.json", func(cp *cert) {
			cp.Prover.Args = []string{"-audit=true"}
		})
		_ = recheckCert(p6, gnoPath, "", false, false)
		runProver = origRun
		if !sawAutoFold {
			t.Errorf("recheckCert with -audit in prover.args did not enable autoFold during verification")
		}
	})

	t.Run("F10_sarif_mode_caps_verdict_at_PARTIAL", func(t *testing.T) {
		old := sarifMode
		defer func() { sarifMode = old }()
		sarifMode = true
		if !isExperimentalRun() {
			t.Fatal("isExperimentalRun() must be true when sarifMode is active")
		}
		c := &cert{
			Package: certPackage{Scope: "package"},
			Result: certResult{
				Proved:  []string{"Id"},
				Vacuity: certVacuity{Contracts: "PASS", Bodies: "PASS"},
			},
		}
		v, _ := verdictOf(c, true)
		if v == verdictProved {
			t.Fatalf("sarif experimental run must cap cert verdict at PARTIAL, got %s", v)
		}
	})

	t.Run("F11_F12_selfcheck_escapes_and_paren_panic_and_vacuity_markers", func(t *testing.T) {
		// 11A: imaginary literal
		if _, tr, _ := translatePackage([]string{writeTempGno(t, "package p\n// @ ensures res0 == 1i\nfunc F() int { return 0 }\n")}, false); !strings.Contains(strings.Join(tr.errs, "\n"), "imaginary literal") {
			t.Errorf("11A: expected imaginary literal refusal, got %v", tr.errs)
		}
		// 11B: non-pure Go function called in spec
		if _, tr, _ := translatePackage([]string{writeTempGno(t, "package p\nfunc Helper(x int) int { return x }\n// @ ensures res0 == Helper(1)\nfunc Caller() int { return Helper(1) }\n")}, false); !strings.Contains(strings.Join(tr.errs, "\n"), "not a pure function") {
			t.Errorf("11B: expected non-pure function refusal, got %v", tr.errs)
		}
		// 11C: acc(PureF(x)) rejected + vacuityVerdict treats Silicon type error as inconclusive
		if _, tr, _ := translatePackage([]string{writeTempGno(t, "package p\n// @ pure\nfunc PureF(x int) int { return x }\n// @ requires acc(PureF(x))\nfunc Bad(x int) {}\n")}, false); !strings.Contains(strings.Join(tr.errs, "\n"), "requires a predicate") {
			t.Errorf("11C: expected acc(PureF) refusal, got %v", tr.errs)
		}
		vac, _, why := vacuityVerdict("Silicon found 1 error.\n  Consistency error: specified location is not a field nor a predicate. (f.vpr@10.1--10.5)\n", []probe{{name: "P", start: 1, assert: 5}}, nil)
		if why == "" || len(vac) > 0 {
			t.Errorf("11C: Silicon type/consistency error must be INCONCLUSIVE, not VACUOUS: vac=%v why=%q", vac, why)
		}
		// A type error in a wording no list names still means nothing ran.
		vac, _, why = vacuityVerdict("Silicon found 1 errors in 0.87s:\n  [0] found incompatible receiver type `Ref` when destructing adt field `Pt_v_n`, expected an adt (f.vpr@3.18--3.31)\n", []probe{{name: "P", start: 1, assert: 5}, {name: "Q", start: 6, assert: 9}}, nil)
		if why == "" || len(vac) > 0 {
			t.Errorf("11C: an unlisted type error must be INCONCLUSIVE, not VACUOUS: vac=%v why=%q", vac, why)
		}
		// 11D: old[L] in contract + cross-method label in selfcheck
		if _, tr, _ := translatePackage([]string{writeTempGno(t, "package p\nfunc A() {\n// @ label L\n}\n// @ ensures old[L](x) == x\nfunc B(x int) {}\n")}, false); !strings.Contains(strings.Join(tr.errs, "\n"), "only allowed inside a function body") {
			t.Errorf("11D: expected old[L] in contract refusal, got %v", tr.errs)
		}
		if faults := selfCheck("method A() {\n  label L\n}\nmethod B(x: Int) {\n  assert old[L](x) == x\n}\n"); len(faults) == 0 {
			t.Errorf("11D: selfCheck must reject cross-method old[L] reference")
		}
		// 11E: pure func recursing via requires
		recVpr := "function LoopEns(n: Int): Int\n  requires LoopEns(n) == 0\n{\n  1\n}\n"
		if faults := selfCheck(recVpr); !strings.Contains(strings.Join(faults, "\n"), "recurses via its precondition") {
			t.Errorf("11E: selfCheck must catch pure func precondition cycle, got %v", faults)
		}
		if ms := measuresOf(recVpr); !strings.Contains(strings.Join(ms, "\n"), "NO TERMINATION PROOF") {
			t.Errorf("11E: measuresOf must not report precondition-recursive pure func as flat, got %v", ms)
		}
		// F-12: unclosed '(' in raw Viper header must not panic
		faults := selfCheck("method Broken(\nmethod F()\n{\n}\n")
		if len(faults) == 0 || !strings.Contains(strings.Join(faults, "\n"), "unclosed") {
			t.Errorf("F-12: expected clean unclosed paren selfcheck fault, got %v", faults)
		}
	})

	t.Run("F13_bodyProbe_adds_callsite_reachability_after_callback", func(t *testing.T) {
		dir := t.TempDir()
		src := `package cblie2
/*@
contract ImpossibleForZero(x int)
  ensures x != 0
@*/
// @ requires cb is ImpossibleForZero
// @ ensures res0 == 999
func Bad(x int, cb func(int)) int {
	if x == 0 {
		cb(0)
		return 0
	}
	return 999
}
`
		p := filepath.Join(dir, "p.gno")
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil || len(tr.errs) > 0 {
			t.Fatalf("translate error: err=%v errs=%v", err, tr.errs)
		}
		bVpr, probes := bodyProbe(vpr)
		found := false
		for _, pr := range probes {
			if strings.Contains(pr.name, "after callback ImpossibleForZero_call") {
				found = true
			}
		}
		if !found || !strings.Contains(bVpr, "Bad__vprobe_cb_") {
			t.Fatalf("bodyProbe must emit call-site reachability probe after callback:\nprobes=%v", probes)
		}
	})

	t.Run("F14A_margin_rule_above_func_not_eaten_as_clause", func(t *testing.T) {
		dir := t.TempDir()
		src := `// PKGPATH: gno.land/r/audit/r9f14a
package r9f14a
var owner address
// @ rule only_owner: owner != old(owner) ==> cur.Previous().Address() == old(owner)
func SetOwner(cur realm, a address) {
	if cur.Previous().Address() != owner {
		panic("unauth")
	}
	owner = a
}
`
		p := filepath.Join(dir, "p.gno")
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		_, tr, err := translatePackage([]string{p}, false)
		if err != nil || len(tr.errs) > 0 {
			t.Fatalf("margin-level // @ rule above func should not be parsed as a function clause: err=%v errs=%v", err, tr.errs)
		}
	})

	t.Run("R9_5_viewRef_index_acc_forward_pure_and_nonframe_IsCurrent", func(t *testing.T) {
		// 1. acc(viewRef(s)[k].Field) is a field permission on an indexed sequence element, not acc(pred).
		vpr := `
field slice_arr: Ref
field Role_Name: Seq[Int]
function viewRef(s: Ref): Seq[Ref]
method Check(s: Ref)
  requires forall k: Int :: 0 <= k && k < |viewRef(s)| ==> acc(viewRef(s)[k].Role_Name, 1/2)
{}
`
		if got := nonPredicateAcc(vpr); len(got) != 0 {
			t.Fatalf("nonPredicateAcc must allow viewRef(s)[k].Field, got %v", got)
		}
		// 2. Forward reference to a same-package `// @ pure` function works without frameMode().
		p1 := writeTempGno(t, `package p
// @ ensures result == myPureKey(a)
func Use(a string) string { return myPureKey(a) }
// @ pure
func myPureKey(a string) string { return a }
`)
		if _, tr, err := translatePackage([]string{p1}, false); err != nil || len(tr.errs) > 0 {
			t.Fatalf("forward // @ pure reference failed: err=%v errs=%v", err, tr.errs)
		}
		// 3. rlm.IsCurrent() in a spec without frameMode() is refused rather than emitting invalid Viper.
		p2 := writeTempGno(t, `package p
// @ use "std/realm"
// @ ensures !rlm.IsCurrent() ==> !result
func Check(_ int, rlm realm) bool {
	if !rlm.IsCurrent() { return false }
	return true
}
`)
		_, tr2, _ := translatePackage([]string{p2}, false)
		if !strings.Contains(strings.Join(tr2.errs, "\n"), "has no pure contract") {
			t.Fatalf("expected IsCurrent without frameMode() to be refused cleanly, got errs=%v", tr2.errs)
		}
		// 4. Fractional/wildcard nested predicate unfolds scale permissions cleanly (avl golden cert).
		fracVpr := `
field Tree_node: Ref
field Node_val: Int
predicate Mem(n: Ref) { acc(n.Node_val) }
predicate TreeMem(t: Ref) { acc(t.Tree_node) && (t.Tree_node != null ==> acc(Mem(t.Tree_node))) }
method ReadHalf(t: Ref)
  requires acc(TreeMem(t), 1/2)
{
}
method ReadWild(t: Ref)
  requires acc(TreeMem(t), wildcard)
{
}
`
		vacFrac, _ := vacuityProbe(fracVpr, nil)
		if !strings.Contains(vacFrac, "unfold acc(Mem((t).Tree_node), 1/2)") {
			t.Fatalf("fractional nested unfold must scale to 1/2:\n%s", vacFrac)
		}
		if !strings.Contains(vacFrac, "unfold acc(Mem((t).Tree_node), wildcard)") {
			t.Fatalf("wildcard nested unfold must scale to wildcard:\n%s", vacFrac)
		}
	})
}

func writeTempGno(t *testing.T, src string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "p.gno")
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}
