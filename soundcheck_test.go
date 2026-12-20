package main

import (
	"os"
	"path/filepath"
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
//  2. an addressed global whose cell pointer (globals().glob_X) is exhaled
//  3. an addressed global whose value cell (globals().glob_X.ptr_Int) is not forgotten
//  4. a pointer global (var P *int) whose pointer field (globals().glob_P) is not forgotten
//     even when its pointee (globals().glob_P.ptr_Int) is forgotten
//  5. a multi-value dynamic call whose forget was dropped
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
		// Clean translation must pass.
		if faults := checkEmittedSoundness(vpr, tr); len(faults) != 0 {
			t.Fatalf("clean translation reported faults: %v", faults)
		}

		// Fault 1: drop slot_reentry() call inside method Call after Hook_Ping(h).
		noReentry := strings.ReplaceAll(vpr, "  slot_reentry()", "  // dropped")
		if faults := checkEmittedSoundness(noReentry, tr); len(faults) == 0 ||
			!strings.Contains(strings.Join(faults, "\n"), "without a following slot_reentry() forget frame") {
			t.Errorf("dropped slot_reentry not caught: %v", faults)
		}

		// Fault 2: erroneously exhale the addressed global's cell pointer globals().glob_Addressed.
		exhaledCellPtr := strings.Replace(vpr,
			"exhale acc(globals().glob_Addressed.ptr_Int, ",
			"exhale acc(globals().glob_Addressed, ", 1)
		if faults := checkEmittedSoundness(exhaledCellPtr, tr); len(faults) == 0 ||
			!strings.Contains(strings.Join(faults, "\n"), "forgets addressed global Addressed's cell pointer") {
			t.Errorf("forgotten addressed-global cell pointer not caught: %v", faults)
		}

		// Fault 3: drop all exhales of addressed global's value cell (globals().glob_Addressed.ptr_Int).
		noCellVal := strings.ReplaceAll(vpr,
			"exhale acc(globals().glob_Addressed.ptr_Int, ",
			"// dropped exhale acc(globals().glob_Addressed.ptr_Int, ")
		if faults := checkEmittedSoundness(noCellVal, tr); len(faults) == 0 ||
			!strings.Contains(strings.Join(faults, "\n"), "without forgetting addressed global Addressed's cell") {
			t.Errorf("missing addressed-global cell value forget not caught: %v", faults)
		}

		// Fault 4: drop all exhales of pointer global globals().glob_PtrGlobal itself
		// (even though globals().glob_PtrGlobal.ptr_Int / tmp0.ptr_Int is still exhaled).
		noPtrGlob := strings.ReplaceAll(vpr,
			"exhale acc(globals().glob_PtrGlobal, ",
			"// dropped exhale acc(globals().glob_PtrGlobal, ")
		if faults := checkEmittedSoundness(noPtrGlob, tr); len(faults) == 0 ||
			!strings.Contains(strings.Join(faults, "\n"), "without forgetting mutable global PtrGlobal") {
			t.Errorf("missing pointer-global forget not caught: %v", faults)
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
			!strings.Contains(strings.Join(faults, "\n"), "without forgetting mutable global total") {
			t.Errorf("dropped multi-value forget not caught: %v", faults)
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
