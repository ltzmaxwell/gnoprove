package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestAttack15Emits: what round 15 proved wrongly and now has its true meaning,
// or is refused.
func TestAttack15Emits(t *testing.T) {
	for name, want := range map[string]string{
		"library_writes_a_promoted_object":     "assert rlm(x.Out_v_In.In_v_B) == 1",
		"library_writes_a_promoted_map":        "// write check: ",
		"method_of_a_promoted_foreign_object":  "// write check: ",
		"library_declares_a_foreign_map_named": "// write check: ",
		"library_returns_a_foreign_map_named":  "// write check: ",
		"increment_of_a_foreign_variable":      "// write check: ",
	} {
		if vpr, _ := realmRun(t, "../../fp/"+name+"/realms", "witness.gno"); !strings.Contains(vpr, want) {
			t.Errorf("%s: no %q in\n%s", name, want, vpr)
		}
	}
	for _, name := range []string{"library_writes_what_a_function_returns", "library_writes_what_a_method_returns", "foreign_object_writes_what_a_function_returns"} {
		_, tr := realmRun(t, "../../fp/"+name+"/realms", "witness.gno")
		if got := strings.Join(tr.errs, "\n"); !strings.Contains(got, "returns to it, which may be another realm's object") {
			t.Errorf("%s: got %q", name, got)
		}
	}
	for name, want := range map[string]string{
		"continue_past_a_pointer_change":        "label cont1\n    p.T_x := 5",
		"struct_built_from_its_own_fields":      "tmp0 := t_c.T_x\n  t_c.T_x := 3\n  t_c.T_y := tmp0",
		"struct_replaced_by_the_next_in_a_list": "n_c.N_w := tmp2",
		"same_with_a_float32":                   "((x == fRound32(fLit_",
	} {
		vpr, errs := attack10(t, name)
		if errs != "" || !strings.Contains(vpr, want) {
			t.Errorf("%s: no %q in the translation, refusals %q", name, want, errs)
		}
	}
}

// TestNamedByPlace: a value of another realm that a place gives another type is
// converted there, and a library writes only what our code may hand it.
func TestNamedByPlace(t *testing.T) {
	_, tr := realmRun(t, "named-by-place", "v.gno")
	src, err := os.ReadFile(filepath.Join("testdata/realms/named-by-place", "v.gno"))
	if err != nil {
		t.Fatal(err)
	}
	cuts, errs := strings.Join(tr.cuts, "\n"), strings.Join(tr.errs, "\n")
	for i, line := range strings.Split(string(src), "\n") {
		if got, want := strings.Contains(cuts, fmt.Sprintf("v.gno:%d ", i+1)), strings.HasSuffix(line, "// CUT"); got != want {
			t.Errorf("line %d %q: cut %v, want %v", i+1, line, got, want)
		}
		if got, want := strings.Contains("\n"+errs, fmt.Sprintf("\n%d:", i+1)), strings.HasSuffix(line, "// REFUSED"); got != want {
			t.Errorf("line %d %q: refused %v, want %v\n%s", i+1, line, got, want, errs)
		}
	}
}
