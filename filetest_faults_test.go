package main

// T114: each once ill-typed filetest either declares the name the backend
// said was undeclared, or refuses the construct by name with `unsupported:`.
// The fixtures are gno's own filetests, extracted by filetests/ (check-filetests.sh).

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var t114Fixtures = []struct {
	dir, want string
	refused   bool
}{
	{"t114-crossrealm0", "field vm_TestRealmObject_Field", false},
	{"t114-crossrealm1", "field vm_TestRealmObject_Field", false},
	{"t114-crossrealm6", "field tests_TestRealmObject2_Field", false},
	{"t114-crossrealm9", "unsupported: assigning a field of the imported package-level variable tests.SomeValue2", true},
	{"t114-crossrealm22", "passing crossrealm_b.FooerGetter to crossrealm.SetFooerGetter is unsupported", true},
	{"t114-zrealm17", "globals().glob_f.Foo_bar := Bar_v_mk(", false},
	{"t114-launder-o-pstamp-closure", "the VM runs it as that package and rejects the write", true},
	{"t114-launder-rdata-conv-val-pun", "launderattack_Tamper_v_mk(", false},
	{"t114-method-expr-defer", "S_Close(", false},
}

func TestT114FiletestFaults(t *testing.T) {
	if len(t114Fixtures) < 9 {
		t.Fatalf("only %d fixtures", len(t114Fixtures))
	}
	for _, c := range t114Fixtures {
		files, _ := filepath.Glob(filepath.Join("testdata/realms", c.dir, "*.gno"))
		if len(files) != 1 {
			t.Errorf("%s: want one .gno, got %v", c.dir, files)
			continue
		}
		vpr, tr, err := translatePackage([]string{files[0]}, false)
		if err != nil {
			t.Errorf("%s: %v", c.dir, err)
			continue
		}
		errs := ""
		if tr != nil {
			errs = strings.Join(tr.errs, "\n")
		}
		if c.refused {
			if !strings.Contains(errs, c.want) {
				t.Errorf("%s: want refusal %q, errors:\n%s", c.dir, c.want, errs)
			}
			continue
		}
		if len(tr.errs) > 0 {
			t.Errorf("%s: refused: %s", c.dir, errs)
			continue
		}
		faults := selfCheck(vpr)
		if len(faults) > 0 {
			t.Errorf("%s: %v", c.dir, faults)
		}
		if !strings.Contains(vpr, c.want) {
			t.Errorf("%s: %q is not declared in the Viper", c.dir, c.want)
		}
	}
	if _, err := os.Stat("testdata/realms/t114-crossrealm0"); err != nil {
		t.Fatal(err)
	}
}
