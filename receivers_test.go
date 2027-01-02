package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A method is refused unless its receiver is written T or *T, T a type
// declared by that name.
func TestReceiverByItsOwnName(t *testing.T) {
	const body = "type T struct{ n int }\n\ntype A = T\n\ntype B = A\n\ntype P = *T\n\nfunc (%s) Get() int { return 7 }\n"
	try := func(files map[string]string) error {
		if len(files) < 3 {
			dir := t.TempDir()
			for name, src := range files {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			_, _, err := translatePackage([]string{filepath.Join(dir, "w.gno")}, false)
			return err
		}
		_, _, err := tryTempRealms(t, files, "w.gno")
		return err
	}
	for recv, plain := range map[string]bool{
		"t T": true, "t *T": true, "T": true, "*T": true, "_ *T": true,
		"t *(T)": false, "t (T)": false, "t (*T)": false, "t (*(T))": false, "*(T)": false, "(T)": false,
		"t A": false, "t *A": false, "*A": false, "_ A": false, "t *B": false, "t P": false, "P": false, "t *(A)": false,
	} {
		src := fmt.Sprintf(body, recv)
		lib := map[string]string{
			"p/gno.land/p/demo/q/gnomod.toml": "module = \"gno.land/p/demo/q\"\ngno = \"0.9\"\n",
			"p/gno.land/p/demo/q/q.gno":       "package q\n\n" + src,
			"w.gno":                           "// PKGPATH: gno.land/r/demo/w\npackage w\n\nimport \"gno.land/p/demo/q\"\n\nfunc F(x *q.T) int { return x.Get() }\n",
		}
		for where, err := range map[string]error{
			"own file": try(map[string]string{"w.gno": "// PKGPATH: gno.land/r/demo/w\npackage w\n\n" + src}),
			"sibling":  try(map[string]string{"w.gno": "// PKGPATH: gno.land/r/demo/w\npackage w\n\nfunc F() int { return 1 }\n", "x.gno": "// PKGPATH: gno.land/r/demo/w\npackage w\n\n" + src}),
			"library":  try(lib),
		} {
			if said := err != nil && strings.Contains(err.Error(), "the receiver of method Get is written"); said == plain {
				t.Errorf("(%s) in the %s: got %v", recv, where, err)
			}
		}
	}
}
