package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestForgetAliasedIfaceElements pins T333: a pointer reached as an interface
// element is forgotten type-wide, so a call that writes p.X through an alias
// leaves the caller's "still 0" claim unproved, and the forget never exhales a
// per-slot permission that could fail.
func TestForgetAliasedIfaceElements(t *testing.T) {
	cases := []struct {
		name, caller, callee string
	}{
		{
			name: "slice",
			caller: `type I interface{ M() }
type T struct{ X int }

func (*T) M() {}

var g []I

// @ ensures res0 == 0
func f() int { p := &T{}; g = []I{p, p}; Set(); return p.X }`,
			callee: `func Set() { g[1].(*T).X = 7 }`,
		},
		{
			name: "map_value",
			caller: `type I interface{ M() }
type T struct{ X int }

func (*T) M() {}

var g map[int]I

// @ ensures res0 == 0
func f() int { p := &T{}; g = map[int]I{0: p, 1: p}; Set(); return p.X }`,
			callee: `func Set() { g[1].(*T).X = 7 }`,
		},
	}
	reForget := regexp.MustCompile(`(?m)^[ \t]*exhale forall hr0: Ref :: \{ hr0\.T_X \}`)
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			a := filepath.Join(dir, "a.gno")
			b := filepath.Join(dir, "b.gno")
			if err := os.WriteFile(a, []byte("package shape\n\n"+c.caller+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(b, []byte("package shape\n\n"+c.callee+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			vpr, tr, err := translatePackage([]string{a}, false)
			if err != nil {
				t.Fatalf("translate: %v", err)
			}
			if got := tr.refusals(); len(got) > 0 {
				t.Fatalf("refused: %v", got)
			}
			if !reForget.MatchString(vpr) {
				t.Fatalf("no type-wide forget of T_X in the emitted Viper:\n%s", vpr)
			}
			if testing.Short() {
				t.Skip("skipping live Docker Silicon test in -short mode")
			}
			vp := filepath.Join(dir, "w.vpr")
			if err := os.WriteFile(vp, []byte(vpr), 0o644); err != nil {
				t.Fatal(err)
			}
			old := noCache
			noCache = true
			defer func() { noCache = old }()
			text := backendRun(vp, "").text
			if !strings.Contains(text, "Postcondition") || !strings.Contains(text, "might not hold") {
				t.Fatalf("the alias write left the false claim proved:\n%s", text)
			}
			for _, bad := range []string{"Exhale might fail", "insufficient permission", "not injective", "UNREACHABLE", "VACUOUS"} {
				if strings.Contains(text, bad) {
					t.Fatalf("the forget is not type-wide (%q):\n%s", bad, text)
				}
			}
			if !reForget.MatchString(vpr) {
				t.Fatalf("no type-wide forget of T_X in the emitted Viper:\n%s", vpr)
			}
		})
	}
}
