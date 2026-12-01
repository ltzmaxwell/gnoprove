package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestAliasedGlobalMapGetsNoContents: a map global stored from another
// name may share its object, so no contract claims its contents whole.
func TestAliasedGlobalMapGetsNoContents(t *testing.T) {
	src := `package p

var (
	a = map[string]int{}
	b = a
	c = map[string]int{}
	d = map[string]int{}
)

func Share() { d = a }

func Set(k string) {
	b[k] = 1
	c[k] = 2
	d[k] = 3
}
`
	f := filepath.Join(t.TempDir(), "p.gno")
	if err := os.WriteFile(f, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	got, _, err := translatePackage([]string{f}, false)
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	if strings.Contains(got, "acc(globals().glob_b.map_") {
		t.Errorf("aliased map b was granted its contents:\n%s", got)
	}
	if strings.Contains(got, "acc(globals().glob_d.map_") {
		t.Errorf("map d, assigned from a, was granted its contents:\n%s", got)
	}
	if !strings.Contains(got, "acc(globals().glob_c.map_Str_Int)") {
		t.Errorf("fresh map c was not granted its contents:\n%s", got)
	}
}

// TestGhostIndexMeansTheGlobal: a contract indexing a package array means the
// global; a parameter of that name means the parameter.
func TestGhostIndexMeansTheGlobal(t *testing.T) {
	src := "package p\n\nvar latest [3]int\n\n// @ ensures latest[0] == 1\nfunc g() { latest[0] = 1 }\n\n" +
		"// @ requires len(latest) > 0 && latest[0] == 1\nfunc h(latest []int) {}\n"
	f := filepath.Join(t.TempDir(), "p.gno")
	if err := os.WriteFile(f, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	got, _, err := translatePackage([]string{f}, false)
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	if !strings.Contains(got, "ensures globals().glob_latest[0] == 1") {
		t.Errorf("g's clause does not name the global:\n%s", got)
	}
	if !strings.Contains(got, "aloc(latest.slice_arr, latest.slice_off + 0)") {
		t.Errorf("h's parameter was read as the global:\n%s", got)
	}
}
