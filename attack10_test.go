package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// attack10 is the translation of a ledger example's witness, and its refusals.
func attack10(t *testing.T, name string) (string, string) {
	t.Helper()
	vpr, tr, err := translatePackage([]string{filepath.Join("fp", name, "witness.gno")}, false)
	if err != nil {
		t.Fatal(err)
	}
	return vpr, strings.Join(tr.refusals(), "\n")
}

// TestAttack10Refused: what round 10 proved wrongly and this cannot model.
func TestAttack10Refused(t *testing.T) {
	for name, want := range map[string]string{
		"bank_balance_as_a_lower_bound":    "because it reads coinbal",
		"pure_function_ending_in_len":      "because it reads what t.s points at",
		"rule_with_an_accented_name":       "the name `é` in a contract",
		"start_value_shares_an_array":      "a package variable's start value shares g",
		"shared_by_an_unchecked_file":      "b.gno shares g",
		"pointer_method_in_a_promise":      "`s.m.IsNil` takes the address of `s.m`",
		"stored_pointer_method_of_a_slice": "the method value .Self keeps the address of g",
	} {
		if _, got := attack10(t, name); !strings.Contains(got, want) {
			t.Errorf("%s: want %q, got %q", name, want, got)
		}
	}
}

// TestAttack10Emits: what round 10 proved wrongly and now has its true meaning.
func TestAttack10Emits(t *testing.T) {
	for name, want := range map[string]string{
		"written_by_an_unchecked_file":  "acc(globals().glob_total",
		"rule_quotes_its_own_name":      "assert b.T_s != Seq(116)",
		"pointer_method_on_a_map_field": "M_IsNil(s.S_m)",
		"library_struct_compared_whole": "exhale acc(p.rand_PCG_hi",
	} {
		vpr, errs := attack10(t, name)
		if errs != "" || !strings.Contains(vpr, want) {
			t.Errorf("%s: no %q in the translation, refusals %q", name, want, errs)
		}
	}
}

// TestSharedByAnUncheckedFile: a scalar whose address another file gives away
// has an address here too, and only a shared array has none (FP-204).
func TestSharedByAnUncheckedFile(t *testing.T) {
	const run = "// @ requires p != nil && owns(*p)\n// @ ensures result == 0\nfunc Run(p *int) int {\n\tx := g\n\t*p = 5\n\treturn g - x\n}"
	refusedWith(t, "a caller may pass the object g holds", run, map[string]string{"q.gno": "package p\n\nvar g = 1\nvar h = &g\n"})
	refusedWith(t, "a caller may pass the object g holds", run, map[string]string{"q.gno": "package p\n\nvar g = 1\n\nfunc At() *int { return &g }\n"})
	refusedWith(t, "", run, map[string]string{"q.gno": "package p\n\nvar g = 1\n"})
}

// TestSidecarDropsNothing: a clause a sidecar file cannot place is an error,
// as it is a refusal in a source file (FP-203).
func TestSidecarDropsNothing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "p.spec.gno")
	if err := os.WriteFile(path, []byte("package p\n\nfunc F() int // @ ensures result == 5\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := parseSidecarFile(path); err == nil {
		t.Error("the clause after `func F() int` was dropped without a word")
	}
}
