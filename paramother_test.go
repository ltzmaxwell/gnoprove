package main

import (
	"regexp"
	"strings"
	"testing"
)

// A full-ownership contract lets the translator assume two slice parameters do
// not alias; a fractional one does not, because an aliased caller is admissible.
func TestSliceDisjointnessPremise(t *testing.T) {
	_, full, err := translatePackage([]string{"testdata/opq/paramother.gno"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(full.premises, "\n"); !strings.Contains(got, "separation: zs != xs assumed by ParamOther") {
		t.Errorf("full-permission premise missing: %q", got)
	}
	// A fraction, one slice, or a `xs != zs ==>` guard admits an aliased caller: no
	// premise about the two, though two slices can still share cells.
	for _, src := range []string{"testdata/opq/paramother_frac.gno", "testdata/opq/w5_selfnamed.gno", "testdata/opq/paramother_cond.gno", "testdata/opq/paramother_prec.gno"} {
		_, tr, err := translatePackage([]string{src}, false)
		if err != nil {
			t.Fatalf("%s: %v", src, err)
		}
		if got := strings.Join(tr.premises, "\n"); regexp.MustCompile(`separation: \w+ != \w+`).MatchString(got) {
			t.Errorf("%s: gained a disjointness premise: %q", src, got)
		}
	}
	// A guard other than a leading `xs != zs ==>` (a ||, a forall) still earns the premise.
	for _, src := range []string{"testdata/opq/paramother_strq.gno", "testdata/opq/paramother_runcond.gno", "testdata/opq/paramother_commcond.gno"} {
		_, tr, err := translatePackage([]string{src}, false)
		if err != nil {
			t.Fatalf("%s: %v", src, err)
		}
		if got := strings.Join(tr.premises, "\n"); !regexp.MustCompile(`separation: (xs != zs|zs != xs)`).MatchString(got) {
			t.Errorf("%s: no disjointness premise: %q", src, got)
		}
	}
	// A rune literal, raw string or comment is not an operator, so a conjunction
	// that only looks conditional still earns the premise.
	for _, src := range []string{"testdata/opq/paramother_str.gno", "testdata/opq/paramother_rune.gno", "testdata/opq/paramother_raw.gno", "testdata/opq/paramother_comblock.gno", "testdata/opq/paramother_comline.gno"} {
		_, tr, err := translatePackage([]string{src}, false)
		if err != nil {
			t.Fatalf("%s: %v", src, err)
		}
		if got := strings.Join(tr.premises, "\n"); !strings.Contains(got, "separation: zs != xs") {
			t.Errorf("%s: lost the disjointness premise: %q", src, got)
		}
	}
}
