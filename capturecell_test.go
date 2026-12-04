package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestCaptureCellType pins T332: a capture temp is declared with the Viper
// type of the cell it holds, so each forget is well-typed and the false
// "still zero" claim fails instead of the backend rejecting the file.
func TestCaptureCellType(t *testing.T) {
	cases := []struct{ name, witness, setter string }{
		{
			name: "ptr_mapk_field",
			witness: `package shape

// @ ensures res0 == 0
func shape_ptr_mapk_field() int {
	p := &T{}
	w0 := H2{V: p}
	w1 := map[H2]int{w0: 0}
	w2 := w1
	Set_ptr_mapk_field(&w2)
	return p.X
}
`,
			setter: `package shape

type T struct {
	X int
}

type H2 struct{ V *T }

// Set_ptr_mapk_field writes X through the shape; a caller with no body
// must not keep the cell's old value.
func Set_ptr_mapk_field(a *map[H2]int) {
	for k := range (*a) {
	k.V.X = 7
	}
}
`,
		},
		{
			name: "cyc_mapk_field",
			witness: `package shape

// @ ensures res0 == 0
func shape_cyc_mapk_field() int {
	p := &T{}
	w0 := H2{V: p}
	w1 := map[H2]int{w0: 0}
	w2_0 := &C0{V: w1}
	w2_1 := &C0{N: w2_0}
	w2_2 := &C0{N: w2_1}
	w2_3 := &C0{N: w2_2}
	w2_4 := &C0{N: w2_3}
	w2_5 := &C0{N: w2_4}
	Set_cyc_mapk_field(w2_5)
	return p.X
}
`,
			setter: `package shape

type T struct {
	X int
}

type C0 struct {
	N *C0
	V map[H2]int
}
type H2 struct{ V *T }

// Set_cyc_mapk_field writes X through the shape; a caller with no body
// must not keep the cell's old value.
func Set_cyc_mapk_field(a *C0) {
	for k := range a.N.N.N.N.N.V {
	k.V.X = 7
	}
}
`,
		},
		{
			name: "cyc_field_arr",
			witness: `package shape

// @ ensures res0 == 0
func shape_cyc_field_arr() int {
	p := &T{}
	w0 := [2]*T{p}
	w1 := H1{V: w0}
	w2_0 := &C0{V: w1}
	w2_1 := &C0{N: w2_0}
	w2_2 := &C0{N: w2_1}
	w2_3 := &C0{N: w2_2}
	w2_4 := &C0{N: w2_3}
	w2_5 := &C0{N: w2_4}
	Set_cyc_field_arr(w2_5)
	return p.X
}
`,
			setter: `package shape

type T struct {
	X int
}

type C0 struct {
	N *C0
	V H1
}
type H1 struct{ V [2]*T }

// Set_cyc_field_arr writes X through the shape; a caller with no body
// must not keep the cell's old value.
func Set_cyc_field_arr(a *C0) {
	a.N.N.N.N.N.V.V[0].X = 7
}
`,
		},
	}
	bad := []string{"undeclared type", "incompatible type", "incompatible receiver type",
		"insufficient permission", "Exhale might fail", "UNREACHABLE", "VACUOUS"}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			for name, src := range map[string]string{"w.gno": tc.witness, "set.gno": tc.setter} {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			vpr, tr, err := translatePackage([]string{filepath.Join(dir, "w.gno")}, false)
			if err != nil {
				t.Fatalf("translate: %v", err)
			}
			if refs := tr.refusals(); len(refs) > 0 {
				t.Fatalf("refused: %v", refs)
			}
			if testing.Short() {
				t.Skip("skipping live Docker Silicon test in -short mode")
			}
			vp := filepath.Join(dir, "w.vpr")
			if err := os.WriteFile(vp, []byte(vpr), 0o644); err != nil {
				t.Fatal(err)
			}
			t.Setenv("GNOPROVE_CACHE", t.TempDir())
			out := backendOutput(vp, "")
			for _, s := range bad {
				if strings.Contains(out, s) {
					t.Errorf("output has %q:\n%s", s, out)
				}
			}
			want := "Postcondition of shape_" + tc.name + " might not hold"
			if !strings.Contains(out, want) {
				t.Errorf("output lacks %q:\n%s", want, out)
			}
		})
	}
}

// captureTyper is the method pair under test, reached through an interface so
// this file still builds when opaque.go is swapped for an older one.
type captureTyper interface {
	captureType(string) string
	captureNullBranch(string, string, string) string
}

// TestCaptureTypeUnit pins the typing rules without a backend. A Seq-typed
// cell gets no null branch; and every index is stripped to the innermost
// element type.
func TestCaptureTypeUnit(t *testing.T) {
	tr := &translator{
		envObjs:   []envObj{{obj: "x", field: "f"}},
		envFields: []string{"field f: Seq[Seq[Ref]]\n"},
	}
	ct, ok := any(tr).(captureTyper)
	if !ok {
		t.Fatal("translator has no captureType/captureNullBranch")
	}
	if got := ct.captureType("x.f[0]"); got != "Seq[Ref]" {
		t.Errorf("x.f[0]: got %q, want Seq[Ref]", got)
	}
	if got := ct.captureType("x.f[0][1]"); got != "Ref" {
		t.Errorf("x.f[0][1]: got %q, want Ref", got)
	}
	if got := ct.captureNullBranch("tmp0", "Seq[Ref]", "  "); got != "" {
		t.Errorf("a Seq temp got a null branch: %q", got)
	}
	if got := ct.captureNullBranch("tmp0", "Ref", "  "); !strings.Contains(got, "tmp0 := null") {
		t.Errorf("a Ref temp got no null branch: %q", got)
	}
}
