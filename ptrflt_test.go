package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPtrFltEmittedOnDemand(t *testing.T) {
	src := `package p

func opaqueCall(x any)

func UseAny(x any) {
	opaqueCall(x)
}

func UseFloatPtr(p *float64) float64 {
	return *p
}
`
	f := filepath.Join(t.TempDir(), "p.gno")
	if err := os.WriteFile(f, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, tr, err := translatePackage([]string{f}, false)
	if err != nil {
		t.Fatalf("translatePackage: %v", err)
	}
	for _, e := range tr.errs {
		if strings.Contains(e, "*float") {
			t.Fatalf("unexpected *float refusal: %s", e)
		}
	}
	if !strings.Contains(vpr, "field ptr_Flt: Flt") {
		t.Fatalf("expected on-demand field ptr_Flt: Flt in vpr:\n%s", vpr)
	}
	if !strings.Contains(vpr, "p.ptr_Flt") {
		t.Fatalf("expected p.ptr_Flt dereference in vpr:\n%s", vpr)
	}
}
