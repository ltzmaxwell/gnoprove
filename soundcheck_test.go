package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func translateSrcWithTranslator(t *testing.T, src string) (string, *translator) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "p.gno")
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, tr, err := translatePackage([]string{p}, false)
	if err != nil {
		t.Fatal(err)
	}
	return vpr, tr
}

// Soundness checker passes on honest dynamic-call translations and catches:
//  1. a dynamic call whose slot_reentry() forget frame was dropped
//  2. an addressed global whose cell pointer (globals().glob_X) is exhaled (even without comments)
//  3. an addressed global whose value cell (globals().glob_X.ptr_Int) is not forgotten
//  4. a pointer global (var P *int) whose pointer field (globals().glob_P) is not forgotten
//     even when its pointee (globals().glob_P.ptr_Int) is forgotten
//  5. a multi-value dynamic call whose forget was dropped
//  6. two dynamic calls in one block where only the second has a forget frame (H1)
//  7. a forget frame hidden inside an `if (c) { ... }` branch (H1)
//  8. a struct global with only one of two fields forgotten (H2)
//  9. an objects-tree global with the wrong `havoc_other()` stub (H3)
// 10. a multi-line requires continuation containing a quantifier trigger `{ f(x) }` (H5)
// 11. a partial `1/2` exhale or conditional `c ==> acc(g)` exhale (M1)
// 12. a comment-only latch line or an assert across `} else {` (M2)
// 13. a user function named `init_cache` (M4)
func TestCheckEmittedSoundnessCatchesViolations(t *testing.T) {
	t.Run("addressed_cell_vs_pointer_global", func(t *testing.T) {
		vpr, tr := translateSrcWithTranslator(t, `package p

type Hook interface{ Ping() }

var Addressed = 10
var PtrGlobal *int

func Init() {
	PtrGlobal = &Addressed
}

func Call(h Hook) int {
	h.Ping()
	if PtrGlobal != nil {
		return Addressed + *PtrGlobal
	}
	return Addressed
}
`)
		if len(tr.errs) != 0 {
			t.Fatalf("unexpected refusals: %v", tr.errs)
		}
		if tr.globalCell["Addressed"] == "" {
			t.Fatalf("expected Addressed to be in t.globalCell")
		}
		if tr.globalCell["PtrGlobal"] != "" {
			t.Fatalf("expected PtrGlobal NOT to be in t.globalCell, got %q", tr.globalCell["PtrGlobal"])
		}
		if faults := checkEmittedSoundness(vpr, tr); len(faults) != 0 {
			t.Fatalf("clean translation reported faults: %v", faults)
		}

		// Fault 1: drop slot_reentry() call inside method Call after Hook_Ping(h).
		noReentry := strings.ReplaceAll(vpr, "  slot_reentry()", "  // dropped")
		if faults := checkEmittedSoundness(noReentry, tr); len(faults) == 0 ||
			!strings.Contains(strings.Join(faults, "\n"), "Hook_Ping") {
			t.Errorf("dropped slot_reentry not caught: %v", faults)
		}

		// Fault 2 (M3): erroneously exhale the addressed global's cell pointer
		// globals().glob_Addressed WITHOUT any forget comment.
		exhaledCellPtr := strings.Replace(vpr,
			"exhale acc(globals().glob_Addressed.ptr_Int, held1) // a call through an interface can re-enter and change this",
			"exhale acc(globals().glob_Addressed, held1)", 1)
		if faults := checkEmittedSoundness(exhaledCellPtr, tr); len(faults) == 0 ||
			!strings.Contains(strings.Join(faults, "\n"), "Addressed") {
			t.Errorf("comment-less forgotten addressed-global cell pointer not caught: %v", faults)
		}

		// Fault 3: drop all exhales of addressed global's value cell (globals().glob_Addressed.ptr_Int).
		noCellVal := strings.ReplaceAll(vpr,
			"exhale acc(globals().glob_Addressed.ptr_Int, ",
			"// dropped exhale acc(globals().glob_Addressed.ptr_Int, ")
		if faults := checkEmittedSoundness(noCellVal, tr); len(faults) == 0 ||
			!strings.Contains(strings.Join(faults, "\n"), "Addressed") {
			t.Errorf("missing addressed-global cell value forget not caught: %v", faults)
		}

		// Fault 4: drop all exhales of pointer global globals().glob_PtrGlobal itself.
		noPtrGlob := strings.ReplaceAll(vpr,
			"exhale acc(globals().glob_PtrGlobal, ",
			"// dropped exhale acc(globals().glob_PtrGlobal, ")
		if faults := checkEmittedSoundness(noPtrGlob, tr); len(faults) == 0 ||
			!strings.Contains(strings.Join(faults, "\n"), "PtrGlobal") {
			t.Errorf("missing pointer-global forget not caught: %v", faults)
		}

		// Fault 5 (M1): replace full exhale with a half (1/2) exhale.
		halfExhale := strings.ReplaceAll(vpr,
			"exhale acc(globals().glob_PtrGlobal, held2)",
			"exhale acc(globals().glob_PtrGlobal, 1/2)")
		halfExhale = strings.ReplaceAll(halfExhale,
			"exhale acc(globals().glob_PtrGlobal, held4)",
			"exhale acc(globals().glob_PtrGlobal, 1/2)")
		if faults := checkEmittedSoundness(halfExhale, tr); len(faults) == 0 ||
			!strings.Contains(strings.Join(faults, "\n"), "PtrGlobal") {
			t.Errorf("partial 1/2 exhale bypass not caught: %v", faults)
		}

		// Fault 6 (M1): replace full exhale with conditional `c ==> acc(...)`.
		condExhale := strings.ReplaceAll(vpr,
			"exhale acc(globals().glob_PtrGlobal, held2)",
			"exhale (true ==> acc(globals().glob_PtrGlobal, held2))")
		condExhale = strings.ReplaceAll(condExhale,
			"exhale acc(globals().glob_PtrGlobal, held4)",
			"exhale (true ==> acc(globals().glob_PtrGlobal, held4))")
		if faults := checkEmittedSoundness(condExhale, tr); len(faults) == 0 ||
			!strings.Contains(strings.Join(faults, "\n"), "PtrGlobal") {
			t.Errorf("conditional ==> exhale bypass not caught: %v", faults)
		}
	})

	t.Run("multivalue_dynamic_call", func(t *testing.T) {
		vpr, tr := translateSrcWithTranslator(t, `package p

type Pair interface{ Get() (int, bool) }

var total int

func Bump(n int) { total += n }

func Run(p Pair) int {
	x, ok := p.Get()
	if ok {
		return total + x
	}
	return total
}
`)
		if len(tr.errs) != 0 {
			t.Fatalf("unexpected refusals: %v", tr.errs)
		}
		if faults := checkEmittedSoundness(vpr, tr); len(faults) != 0 {
			t.Fatalf("clean multi-value dynamic call reported faults: %v", faults)
		}
		noForget := strings.ReplaceAll(vpr, "exhale acc(globals().glob_total, ", "// dropped ")
		if faults := checkEmittedSoundness(noForget, tr); len(faults) == 0 ||
			!strings.Contains(strings.Join(faults, "\n"), "total") {
			t.Errorf("dropped multi-value forget not caught: %v", faults)
		}
	})

	// H1a & H1b: synthetic Viper cases for two dynamic calls sharing one frame,
	// and a forget frame nested inside an `if (c) { ... }` branch.
	t.Run("h1_two_calls_one_frame_and_branch_only_forget", func(t *testing.T) {
		tr := &translator{
			dynamic:    map[string]bool{"Hook_A": true, "Hook_B": true},
			globals:    map[string]string{"x": "Int"},
			globalNeed: map[string][]string{"F": {"x"}},
		}

		// Two calls: Hook_A has NO forget, Hook_B has slot_reentry() + exhale.
		twoCalls := `
method Hook_A(h: Ref)
method Hook_B(h: Ref)
method slot_reentry()
method F(h: Ref)
  requires acc(globals().glob_x)
{
  Hook_A(h)
  Hook_B(h)
  slot_reentry()
  exhale acc(globals().glob_x, write)
  inhale acc(globals().glob_x, write)
}
`
		if faults := checkEmittedSoundness(twoCalls, tr); len(faults) == 0 ||
			!strings.Contains(strings.Join(faults, "\n"), "Hook_A") {
			t.Errorf("H1: second call's forget masked first call's missing forget: %v", faults)
		}

		// Branch-only forget inside `if (c) { ... }`.
		branchOnly := `
method Hook_A(h: Ref)
method slot_reentry()
method F(h: Ref, c: Bool)
  requires acc(globals().glob_x)
{
  Hook_A(h)
  if (c) {
    slot_reentry()
    exhale acc(globals().glob_x, write)
    inhale acc(globals().glob_x, write)
  }
}
`
		if faults := checkEmittedSoundness(branchOnly, tr); len(faults) == 0 ||
			!strings.Contains(strings.Join(faults, "\n"), "Hook_A") {
			t.Errorf("H1: branch-only forget inside if(c) passed: %v", faults)
		}
	})

	// H2: struct global with two fields where only one field is forgotten.
	t.Run("h2_struct_global_partial_field_forget", func(t *testing.T) {
		vpr, tr := translateSrcWithTranslator(t, `package p

type Hook interface{ Ping() }
type S struct{ A, B int }

var s S

func Set() { s.A = 1; s.B = 2 }

func Read(h Hook) int {
	h.Ping()
	return s.A + s.B
}
`)
		if len(tr.errs) != 0 {
			t.Fatalf("unexpected refusals: %v", tr.errs)
		}
		if faults := checkEmittedSoundness(vpr, tr); len(faults) != 0 {
			t.Fatalf("clean struct global reported faults: %v", faults)
		}
		// The cell stays and each field is forgotten through a copy of it taken
		// after the call: s.B left out, or the copy taken too late, is stale.
		exhaleB := regexp.MustCompile(`exhale acc\(tmp\d+\.S_B, `)
		if !exhaleB.MatchString(vpr) || strings.Contains(vpr, "exhale acc(globals().glob_s, ") {
			t.Fatalf("want the fields forgotten and not the cell:\n%s", vpr)
		}
		const copied = "  if (perm(globals().glob_s) > none) {\n"
		for name, bad := range map[string]string{
			"only S.A forgotten": exhaleB.ReplaceAllString(vpr, "// dropped "),
			"copy taken late":    strings.ReplaceAll(vpr, copied, "  slot_reentry()\n"+copied),
		} {
			if faults := checkEmittedSoundness(bad, tr); !strings.Contains(strings.Join(faults, "\n"), "struct global s") {
				t.Errorf("H2: %s: not caught: %v", name, faults)
			}
		}
	})

	// H3: objects-tree global satisfied by wrong havoc_other() stub.
	t.Run("h3_wrong_tree_havoc_stub", func(t *testing.T) {
		tr := &translator{
			dynamic:    map[string]bool{"Hook_Ping": true},
			globals:    map[string]string{"objs": "Ref"},
			globalNeed: map[string][]string{"F": {"objs"}},
			tinv:       treeInvState{objTrees: map[string]*objModel{"objs": {}}},
		}
		wrongTree := `
method Hook_Ping(h: Ref)
method slot_reentry()
method havoc_other()
method F(h: Ref)
  requires acc(globals().glob_objs)
{
  Hook_Ping(h)
  slot_reentry()
  havoc_other()
}
`
		if faults := checkEmittedSoundness(wrongTree, tr); len(faults) == 0 ||
			!strings.Contains(strings.Join(faults, "\n"), "objects-tree global objs") {
			t.Errorf("H3: wrong havoc_other() satisfied tree global objs: %v", faults)
		}
		rightTree := strings.ReplaceAll(wrongTree, "havoc_other", "havoc_objs")
		if faults := checkEmittedSoundness(rightTree, tr); len(faults) != 0 {
			t.Errorf("H3: exact havoc_objs() rejected: %v", faults)
		}
	})

	// H5: multi-line requires with quantifier trigger `{ f(x) }` must not close body early.
	t.Run("h5_multiline_requires_with_trigger", func(t *testing.T) {
		tr := &translator{
			dynamic:    map[string]bool{"Hook_Ping": true},
			globals:    map[string]string{"x": "Int"},
			globalNeed: map[string][]string{"F": {"x"}},
		}
		vpr := `
method Hook_Ping(h: Ref)
method slot_reentry()
method F(h: Ref)
  requires acc(globals().glob_x) &&
    (forall i: Int :: { f(i) } 0 <= i ==> true)
{
  Hook_Ping(h)
}
`
		if faults := checkEmittedSoundness(vpr, tr); len(faults) == 0 ||
			!strings.Contains(strings.Join(faults, "\n"), "Hook_Ping") {
			t.Errorf("H5: multi-line requires trigger caused method F body to be skipped: %v", faults)
		}
	})

	// M2 & M4: comment-only latch, `} else {` latch boundary, and user function `init_cache`.
	t.Run("m2_latch_comment_and_m4_init_cache", func(t *testing.T) {
		tr := &translator{
			dynamic:        map[string]bool{"Hook_Ping": true},
			globals:        map[string]string{"x": "Int", "busy": "Bool"},
			globalNeed:     map[string][]string{"init_cache": {"x", "busy"}},
			reentrantHavoc: map[string][]string{latchKey("init_cache"): {"busy"}},
		}
		commentOnlyLatch := `
method Hook_Ping(h: Ref)
method slot_reentry()
method init_cache(h: Ref)
  requires acc(globals().glob_x) && acc(globals().glob_busy)
{
  // noreentry latch must be held across dynamic call
  Hook_Ping(h)
  slot_reentry()
}
`
		if faults := checkEmittedSoundness(commentOnlyLatch, tr); len(faults) == 0 ||
			!strings.Contains(strings.Join(faults, "\n"), "init_cache") {
			t.Errorf("M2/M4: comment-only latch or init_cache name bypass not caught: %v", faults)
		}

		elseBranchLatch := `
method Hook_Ping(h: Ref)
method slot_reentry()
method init_cache(h: Ref, c: Bool)
  requires acc(globals().glob_x) && acc(globals().glob_busy)
{
  if (c) {
    assert globals().glob_busy
  } else {
    Hook_Ping(h)
    slot_reentry()
  }
}
`
		if faults := checkEmittedSoundness(elseBranchLatch, tr); len(faults) == 0 ||
			!strings.Contains(strings.Join(faults, "\n"), "init_cache") {
			t.Errorf("M2: latch assert in prior if-branch leaked across '} else {': %v", faults)
		}
	})

	// Round-2 audit hardening: H3 prefix collision, M1 perm allowlist, M2 exact
	// latch + write invalidation + multi-latch, H2 non-acc fail-closed, goto,
	// and user function named init_1.
	t.Run("r2_h3_prefix_m1_allowlist_m2_latch_h2_nonacc_goto_init1", func(t *testing.T) {
		// H3: havoc_foo_bar() must NOT satisfy tree global foo.
		trTree := &translator{
			dynamic:    map[string]bool{"Hook_Ping": true},
			globals:    map[string]string{"foo": "Ref"},
			globalNeed: map[string][]string{"F": {"foo"}},
			tinv:       treeInvState{objTrees: map[string]*objModel{"foo": {}}},
		}
		badTreePrefix := `
method Hook_Ping(h: Ref)
method havoc_foo_bar()
method slot_reentry()
method F(h: Ref)
  requires acc(globals().glob_foo)
{
  Hook_Ping(h)
  havoc_foo_bar()
  slot_reentry()
}
`
		if faults := checkEmittedSoundness(badTreePrefix, trTree); len(faults) == 0 {
			t.Errorf("H3: havoc_foo_bar() erroneously satisfied objects tree global foo")
		}

		// M1: ternary exhale, ternary perm, (none), and unbound local perm must ALL fail.
		trBasic := &translator{
			dynamic:    map[string]bool{"Hook_Ping": true},
			globals:    map[string]string{"x": "Int"},
			globalNeed: map[string][]string{"F": {"x"}},
		}
		for name, exhaleStmt := range map[string]string{
			"ternary_outer": "exhale c ? acc(globals().glob_x) : true",
			"ternary_perm":  "exhale acc(globals().glob_x, c ? write : none)",
			"paren_none":    "exhale acc(globals().glob_x, (none))",
			"unbound_local": "exhale acc(globals().glob_x, p)",
		} {
			vpr := "\nmethod Hook_Ping(h: Ref)\nmethod slot_reentry()\nmethod F(h: Ref, c: Bool, p: Perm)\n  requires acc(globals().glob_x)\n{\n  Hook_Ping(h)\n  " + exhaleStmt + "\n  slot_reentry()\n}\n"
			if faults := checkEmittedSoundness(vpr, trBasic); len(faults) == 0 {
				t.Errorf("M1 (%s): %q erroneously accepted as full exhale", name, exhaleStmt)
			}
		}

		// M2: assert G.busy == false, intervening write G.busy := false, and missing 2nd latch.
		trLatch := &translator{
			dynamic:        map[string]bool{"Hook_Ping": true},
			globals:        map[string]string{"x": "Int", "busy1": "Bool", "busy2": "Bool"},
			globalNeed:     map[string][]string{"F": {"x", "busy1", "busy2"}},
			reentrantHavoc: map[string][]string{latchKey("F"): {"busy1", "busy2"}},
		}
		for name, preCall := range map[string]string{
			"eq_false":    "assert globals().glob_busy1 == false\n  assert globals().glob_busy2",
			"intervening": "assert globals().glob_busy1\n  assert globals().glob_busy2\n  globals().glob_busy1 := false",
			"only_one":    "assert globals().glob_busy1",
		} {
			vpr := "\nmethod Hook_Ping(h: Ref)\nmethod slot_reentry()\nmethod F(h: Ref)\n  requires acc(globals().glob_x) && acc(globals().glob_busy1) && acc(globals().glob_busy2)\n{\n  " + preCall + "\n  Hook_Ping(h)\n  slot_reentry()\n}\n"
			if faults := checkEmittedSoundness(vpr, trLatch); len(faults) == 0 {
				t.Errorf("M2 (%s): invalid latch sequence erroneously bypassed forget check", name)
			}
		}

		// H2: non-acc term in globalStructFields must fail closed.
		win := []string{"  exhale acc(globals().glob_s.S_A)"}
		if windowExhalesAllStructFields(win, []string{"acc(globals().glob_s.S_A)", "Inner(globals().glob_s.S_B)"}) {
			t.Errorf("H2: non-acc term in fieldTerms silently succeeded")
		}

		// M1 flow-sensitive heldVars: branch-only perm binding, multi-target
		// overwrite (`w, v := ...`), intervening inhale, and perm-after-exhale must ALL fail.
		for name, body := range map[string]string{
			"branch_perm":      "if (c) { v := perm(globals().glob_x) }\n  exhale acc(globals().glob_x, v)",
			"multitarget_clob": "v := perm(globals().glob_x)\n  w, v := Pair()\n  exhale acc(globals().glob_x, v)",
			"intervening_inh":  "v := perm(globals().glob_x)\n  inhale acc(globals().glob_x, 1/2)\n  exhale acc(globals().glob_x, v)",
			"perm_after":       "exhale acc(globals().glob_x, v)\n  v := perm(globals().glob_x)",
		} {
			vpr := "\nmethod Hook_Ping(h: Ref)\nmethod Pair() returns (a: Int, b: Perm)\nmethod slot_reentry()\nmethod F(h: Ref, c: Bool)\n  requires acc(globals().glob_x)\n{\n  var v: Perm\n  var w: Int\n  Hook_Ping(h)\n  " + body + "\n  slot_reentry()\n}\n"
			if faults := checkEmittedSoundness(vpr, trBasic); len(faults) == 0 {
				t.Errorf("M1 (%s): stale/branch/post-inhale held perm binding erroneously accepted", name)
			}
		}
		if windowExhalesFullLoc([]string{
			"  v := perm(globals().glob_x)",
			"  w, v := Pair()",
			"  exhale acc(globals().glob_x, v)",
		}, "globals().glob_x") {
			t.Errorf("M1 (direct windowExhalesFullLoc): multi-target assignment failed to invalidate v")
		}

		// Low: goto between dynamic call and forget must fail.
		gotoVpr := `
method Hook_Ping(h: Ref)
method slot_reentry()
method F(h: Ref)
  requires acc(globals().glob_x)
{
  Hook_Ping(h)
  goto skip
  exhale acc(globals().glob_x)
  slot_reentry()
  label skip
}
`
		if faults := checkEmittedSoundness(gotoVpr, trBasic); len(faults) == 0 {
			t.Errorf("Low: goto before forget was not caught")
		}

		// Low: user Gno function named init_1 (present in gnoNames) must NOT be skipped.
		trInit1 := &translator{
			dynamic:    map[string]bool{"Hook_Ping": true},
			globals:    map[string]string{"x": "Int"},
			globalNeed: map[string][]string{"init_1": {"x"}},
			gnoNames:   map[string]string{"init_1": "init_1"},
		}
		init1Vpr := `
method Hook_Ping(h: Ref)
method slot_reentry()
method init_1(h: Ref)
  requires acc(globals().glob_x)
{
  Hook_Ping(h)
  slot_reentry()
}
`
		if faults := checkEmittedSoundness(init1Vpr, trInit1); len(faults) == 0 {
			t.Errorf("Low: user Gno function init_1 was erroneously skipped as package init")
		}
	})
}

// Every fixture that passes selfCheck must also pass checkEmittedSoundness.
func TestCheckEmittedSoundnessFixtures(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping fixture sweep in -short mode")
	}
	for _, gno := range gnoFiles(t) {
		t.Run(short(gno), func(t *testing.T) {
			res := cachedTranslate("", gno)
			if res.err != nil {
				t.Fatalf("translate: %v", res.err)
			}
			if len(res.soundFaults) > 0 {
				t.Errorf("soundness check faults:\n%s", strings.Join(res.soundFaults, "\n"))
			}
		})
	}
}

// Two package structs of one shape share field names in the file; the check
// must look for the shared name, and still see a field that is not forgotten.
func TestSoundcheckUnifiedFieldNames(t *testing.T) {
	vpr, tr := translateSrcWithTranslator(t, `package p

type A struct{ X *int }
type B struct{ X *int }

var a A
var b B
var hook func()

func Set(p *int) { a.X = p; b.X = p; hook = nil }

func F() bool {
	same := a.X == b.X
	hook()
	return same
}
`)
	if len(tr.errs) > 0 {
		t.Fatalf("refused: %v", tr.errs)
	}
	if faults := checkEmittedSoundness(vpr, tr); len(faults) != 0 {
		t.Fatalf("faults on a file that forgets both structs: %v", faults)
	}
	if len(tr.fieldRename) == 0 {
		t.Fatal("the two structs were not given one set of field names")
	}
	// Forget only part of every field: both structs must now be reported.
	bad := regexp.MustCompile(`(exhale acc\(\S+\.[AB]_X, )held\d+\)`).ReplaceAllString(vpr, "${1}1/4)")
	faults := strings.Join(checkEmittedSoundness(bad, tr), "\n")
	for _, g := range []string{"global a ", "global b "} {
		if bad == vpr || !strings.Contains(faults, g) {
			t.Errorf("a field of %sis kept, and the check said: %s", g, faults)
		}
	}
}
