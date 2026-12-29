package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestAttack14Emits: what round 14 proved wrongly and now has its true meaning,
// or is refused.
func TestAttack14Emits(t *testing.T) {
	for name, want := range map[string]string{
		"field_named_result":               "ensures z == P_v_mk(5, 0)",
		"field_named_result_2":             "ensures y == P_v_mk(5, 0)",
		"decimal_beside_a_float32":         "ensures res0 == (fEq(x, fRound32(fLit_0_10000000149011612())))",
		"decimal_beside_a_float32_field":   "requires fEq(t.T_v_x, fRound32(fLit_0_10000000149011612()))",
		"decimals_added_in_a_promise":      "ensures res0 == (fEq(x, fLit_0_3()))",
		"decimals_multiplied_in_a_promise": "ensures res0 == (fLt(x, fLit_0_3()))",
	} {
		vpr, errs := attack10(t, name)
		if errs != "" || !strings.Contains(vpr, want) {
			t.Errorf("%s: no %q in the translation, refusals %q", name, want, errs)
		}
	}
	for _, name := range []string{"loop_step_runs_a_map_call_twice", "loop_step_runs_a_callback_twice"} {
		if _, errs := attack10(t, name); !strings.Contains(errs, "cannot be split here to show that order (a loop step)") {
			t.Errorf("%s: got %q", name, errs)
		}
	}
	for name, want := range map[string]string{
		"exported_variable_and_a_library_value":   "exhale acc(globals().glob_X, ",
		"exported_variable_and_a_function_result": "exhale acc(globals().glob_X, ",
		"exported_variable_and_a_method_result":   "exhale acc(globals().glob_X, ",
		"exported_variable_and_a_value_handed_on": "exhale acc(globals().glob_X, ",
		"exported_variable_and_a_panic_value":     "exhale acc(globals().glob_X, ",
		"variable_holding_a_foreign_pointer":      "assert pp.ptr_Ref != null ==> rlm(pp.ptr_Ref) == 1",
		"interface_holding_a_foreign_pointer":     "assert pp.ptr_Ref != null ==> rlm(pp.ptr_Ref) == 1",
		"library_clears_a_foreign_map":            "(q_c.ptr_Ref != null ==> rlm(q_c.ptr_Ref) == 1)",
	} {
		if vpr, _ := realmRun(t, "../../fp/"+name+"/realms", "witness.gno"); !strings.Contains(vpr, want) {
			t.Errorf("%s: no %q in\n%s", name, want, vpr)
		}
	}
	for _, name := range []string{"exported_coins_read_by_a_helper", "exported_coins_only_in_a_promise"} {
		_, tr := realmRun(t, "../../fp/"+name+"/realms", "witness.gno")
		if got := strings.Join(tr.errs, "\n"); !strings.Contains(got, "may run code of others beside the coins in Fee") {
			t.Errorf("%s: got %q", name, got)
		}
	}
}

// TestConstantsInRules: a constant number in a rule has the value the compiler
// gives it, rounded once where it is used.
func TestConstantsInRules(t *testing.T) {
	const head = "package p\n\nconst C float32 = 0.1\n\n// @ ensures result == ("
	for rule, want := range map[string]string{
		"x == C":                  "fEq(x, fRound32(fLit_0_10000000149011612()))",
		"x == 3/2":                "fEq(x, fRound32(fLit_1()))",
		"x == 3/2.0":              "fEq(x, fRound32(fLit_1_5()))",
		"x == -(1 - 0.5)":         "fEq(x, fRound32(fLit_neg0_5()))",
		"x + 1 > 0.1*2":           "fRound32(fAdd(x, fRound32(fLit_1())))",
		"x == ite(x > 0, 0.1, x)": "fEq(x, (fLt(fRound32(fLit_0()), x) ? fRound32(fLit_0_10000000149011612()) : x))",
	} {
		out, errs := translateSrc(t, head+rule+")\nfunc F(x float32) bool { return x > 1 }\n")
		if len(errs) > 0 || !strings.Contains(out, want) {
			t.Errorf("%s: no %q, refusals %q", rule, want, errs)
		}
	}
	for rule, want := range map[string]string{
		"x == ite(x > 0, 0.1, 0.2)": "is a choice between constants",
		"x == 1e39":                 "does not fit a float32",
	} {
		_, errs := translateSrc(t, head+rule+")\nfunc F(x float32) bool { return x > 1 }\n")
		if !strings.Contains(strings.Join(errs, "\n"), want) {
			t.Errorf("%s: want %q, got %q", rule, want, errs)
		}
	}
}

// TestRealmWithoutAPath: a file that names no package path is read as a library,
// which the output says, unless something in it only a realm can have.
func TestRealmWithoutAPath(t *testing.T) {
	const head = "package p\n\ntype H interface{ Run() }\n\nvar X = 100\n\n"
	const run = "// @ ensures X == old(X)\nfunc Run(h H) { h.Run() }\n"
	for name, c := range map[string]struct {
		dir, src string
		realm    bool
	}{
		"nothing":           {"", head + run, false},
		"crossing function": {"", head + "func Set(cur realm) {}\n\n" + run, true},
		"a realm's folder":  {"gno.land/r/demo/p", head + run, true},
		"a library's":       {"gno.land/p/demo/p", head + run, false},
	} {
		dir := filepath.Join(t.TempDir(), c.dir)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		writeFiles(t, dir, map[string]string{"p.gno": c.src})
		vpr, tr, err := translatePackage([]string{filepath.Join(dir, "p.gno")}, false)
		if err != nil {
			t.Fatal(err)
		}
		line := tr.asLibraryLine()
		if got := forgets(vpr, "globals().glob_X"); got != c.realm || strings.Contains(line, "): X") == c.realm {
			t.Errorf("%s: X forgotten = %v, want %v; %q", name, got, c.realm, line)
		}
	}
}
