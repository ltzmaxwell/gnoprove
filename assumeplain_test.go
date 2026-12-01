package main

import (
	"slices"
	"testing"
)

// A plain ghost assume is a premise nothing checks, as a raw one is: it
// reaches PREMISES, and so the certificate and check-untested.
func TestPlainAssumeIsAPremise(t *testing.T) {
	_, tr, err := translatePackage([]string{"testdata/assumeplain.gno"}, false)
	if err != nil {
		t.Fatal(err)
	}
	want := "One: x == 0 (assume)"
	untested, _ := splitPremises(tr.premises, tr.oracleChecked)
	if !slices.Contains(untested, want) {
		t.Errorf("want %q among the untested premises, got %q", want, untested)
	}
}
