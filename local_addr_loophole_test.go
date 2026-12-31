package main

import (
	"os"
	"strings"
	"testing"
)

// TestLocalAddr: &local of a struct literal stored into package state is an
// allocation by the realm, so the later load is stamped; a pointer obtained
// from another realm is not.
func TestLocalAddr(t *testing.T) {
	vpr, tr := realmRun(t, "c107d-localaddr", "v.gno")
	for _, e := range tr.errs {
		if strings.Contains(e, "unsupported") {
			t.Errorf("localaddr refused: %s", e)
		}
	}
	for _, want := range []string{
		"inhale rlm(c_c) == 1",
		"inhale rlm(globals().glob_b[0]) == 1 // into own package storage",
		"assert rlm(globals().glob_b[0]) == 1 // write check: cannot directly modify readonly tainted object",
		"requires acc(globals().glob_b) && |globals().glob_b| == 1 && (globals().glob_b[0] != null ==> acc(globals().glob_b[0].B_A))",
		"ensures acc(globals().glob_b) && |globals().glob_b| == 1 && (globals().glob_b[0] != null ==> acc(globals().glob_b[0].B_A))",
	} {
		if !strings.Contains(vpr, want) {
			t.Errorf("localaddr: missing %q", want)
		}
	}
	if got := strings.Count(vpr, "A_v_n, 1/2)"); got != 0 {
		t.Errorf("localaddr: value-struct field got a heap permission term (%d):\n%s", got, vpr)
	}
	if got := strings.Count(vpr, "(globals().glob_b[0] != null ==> acc(globals().glob_b[0].B_A))"); got < 2 {
		t.Errorf("localaddr: the value-struct field permission is missing (got %d):\n%s", got, vpr)
	}

	vpr, tr = realmRun(t, "c107d-localaddr2", "v.gno")
	for _, e := range tr.errs {
		if strings.Contains(e, "unsupported") {
			t.Errorf("localaddr2 refused: %s", e)
		}
	}
	if !strings.Contains(vpr, "inhale rlm(globals().glob_b[0]) == 1 // into own package storage") {
		t.Errorf("localaddr2: the two-element b[*] was not stamped at the load:\n%s", vpr)
	}
	for _, want := range []string{
		"requires acc(globals().glob_b) && |globals().glob_b| == 2 && (globals().glob_b[0] != null ==> acc(globals().glob_b[0].B_A))",
		"ensures acc(globals().glob_b) && |globals().glob_b| == 2 && (globals().glob_b[0] != null ==> acc(globals().glob_b[0].B_A))",
		"ensures globals().glob_b[0].B_A == ",
	} {
		if !strings.Contains(vpr, want) {
			t.Errorf("localaddr2: missing %q", want)
		}
	}
	if strings.Contains(vpr, "A_n, 1/2)") {
		t.Errorf("localaddr2: the old pointee's field is in the frame:\n%s", vpr)
	}

	vpr, tr = realmRun(t, "c107d-ptrslice", "v.gno")
	for _, e := range tr.errs {
		if strings.Contains(e, "unsupported") {
			t.Errorf("ptrslice refused: %s", e)
		}
	}
	if strings.Contains(vpr, "|globals().glob_s|") {
		t.Errorf("ptrslice: inferred a length of a slice header:\n%s", vpr)
	}
	if strings.Contains(vpr, "glob_s[0]") {
		t.Errorf("ptrslice: indexed a slice header as a sequence:\n%s", vpr)
	}

	vpr, tr = realmRun(t, "c107d-localaddr_bad", "v.gno")
	for _, e := range tr.errs {
		if strings.Contains(e, "unsupported") {
			t.Errorf("localaddr_bad refused: %s", e)
		}
	}
	if !strings.Contains(vpr, "// write check: cannot directly modify readonly tainted object") {
		t.Errorf("localaddr_bad: the write through the foreign pointer is not checked:\n%s", vpr)
	}
	if strings.Contains(vpr, "into own package storage") {
		t.Errorf("localaddr_bad: a foreign pointer was stamped at the load")
	}
}

// TestRefStruct: p := &s of a struct-valued package variable is the
// variable's location, so a field write through p carries its permissions.
func TestRefStruct(t *testing.T) {
	vpr, tr := realmRun(t, "c107d-refstruct", "v.gno")
	for _, e := range tr.errs {
		if strings.Contains(e, "unsupported") {
			t.Errorf("refstruct refused: %s", e)
		}
	}
	if !strings.Contains(vpr, "globals().glob_s.S_A := 20") {
		t.Errorf("refstruct: the write does not go through the variable's location:\n%s", vpr)
	}
	if strings.Contains(vpr, "p.S_A := 20") {
		t.Errorf("refstruct: the field write names the pointer local, not the variable")
	}
	if !strings.Contains(vpr, "requires acc(globals().glob_s) && acc(globals().glob_s.S_A)") ||
		strings.Contains(vpr, "acc(globals().glob_s.S_A, 1/2)") {
		t.Errorf("refstruct: the aliased write did not infer full field permission:\n%s", vpr)
	}
}

// TestCut: a /p/ type-pun converter handed another realm's readonly pointer
// reports the CUT at the call that hands it over.
func TestCut(t *testing.T) {
	_, tr := realmRun(t, "c107d-cut", "v.gno")
	want := "conversion at v.gno:13 from a value that may be another realm's object cuts the path"
	if got := strings.Join(tr.cuts, "\n"); !strings.Contains(got, want) {
		t.Errorf("cuts = %q, want %q", got, want)
	}
}

// TestLoophole: the five known-open borrow-rule-#2 tests are listed with
// their own comment's phrase, and the scorer and README name the class.
func TestLoophole(t *testing.T) {
	b, err := os.ReadFile("filetests/loopholes.txt")
	if err != nil {
		t.Fatal(err)
	}
	files := []string{
		"zrealm_launder_e_pattack_via_method.gno",
		"zrealm_launder_h_pcallback.gno",
		"zrealm_launder_i_nilrecv.gno",
		"zrealm_launder_k_sliceparam.gno",
		"zrealm_launder_l_anyparam.gno",
	}
	n := 0
	for _, l := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(l, "gnovm/tests/files/zrealm_launder_") {
			n++
		}
	}
	if n != 5 {
		t.Errorf("loopholes.txt lists %d files, want 5", n)
	}
	for _, f := range files {
		if !strings.Contains(string(b), f) {
			t.Errorf("loopholes.txt does not name %s", f)
		}
	}
	for path, want := range map[string]string{
		"filetests/score.go": "known-open VM loophole (the model follows the spec)",
		"docs/details.md":    "filetests/loopholes.txt",
		"docs/language.md":   "loophole",
	} {
		got, err := os.ReadFile(path)
		if err != nil {
			t.Error(err)
			continue
		}
		if !strings.Contains(string(got), want) {
			t.Errorf("%s does not mention %q", path, want)
		}
	}
}
