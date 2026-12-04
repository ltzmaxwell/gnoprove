package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMapDeleteTranslation(t *testing.T) {
	dir := t.TempDir()
	src := `package mdel

// @ requires owns(m)
// @ ensures  owns(m)
// @ ensures  !has(m, k)
// @ ensures  forall j string :: {has(m, j)} j != k ==> has(m, j) == old(has(m, j))
// @ ensures  forall j string :: {has(m, j)} j != k && has(m, j) ==> m[j] == old(m[j])
// @ ensures  len(m) == old(len(m)) - ite(old(has(m, k)), 1, 0)
func Remove(m map[string]int, k string) {
	delete(m, k)
}

func DeleteNil() {
	var m map[string]int
	delete(m, "missing")
}
`
	path := filepath.Join(dir, "mdel.gno")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, tr, err := translatePackage([]string{path}, false)
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	if len(tr.errs) > 0 {
		t.Fatalf("unexpected refusals: %v", tr.errs)
	}
	if faults := selfCheck(vpr); len(faults) > 0 {
		t.Fatalf("selfCheck faults: %v", faults)
	}
	for _, want := range []string{
		"method mapDelete_Str_Int(m: Ref, k: Seq[Int])",
		"mapDelete_Str_Int(m, k)",
		"!(k in domain(m.map_Str_Int))",
	} {
		if !strings.Contains(vpr, want) {
			t.Errorf("missing %q in generated Viper:\n%s", want, vpr)
		}
	}
}
