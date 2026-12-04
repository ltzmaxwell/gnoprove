package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestForgetAliasedElements pins T331: a pointer reached through a container
// element is forgotten type-wide, so a call that writes p.X through an alias
// leaves the caller's "still 0" claim unproved, and the forget itself never
// exhales a per-slot permission that could fail.
func TestForgetAliasedElements(t *testing.T) {
	cases := []struct {
		name, field, caller, callee string
	}{
		{
			name:  "slice",
			field: "T_X",
			caller: `type T struct{ X int }

// @ ensures res0 == 0
func f() int { p := &T{}; w := []*T{p, p}; Set(&w); return p.X }`,
			callee: `func Set(a *[]*T) { (*a)[1].X = 7 }`,
		},
		{
			name:  "map_value",
			field: "T_X",
			caller: `type T struct{ X int }

// @ ensures res0 == 0
func f() int { p := &T{}; w := map[string]*T{"a": p, "b": p}; Set(&w); return p.X }`,
			callee: `func Set(a *map[string]*T) { (*a)["b"].X = 7 }`,
		},
		{
			name:  "map_key",
			field: "T_X",
			caller: `type T struct{ X int }

// @ ensures res0 == 0
func f() int { p := &T{}; w := map[*T]int{p: 1}; Set(&w); return p.X }`,
			callee: `func Set(a *map[*T]int) { for k := range *a { k.X = 7 } }`,
		},
		{
			name:  "holder_field",
			field: "T_X",
			caller: `type T struct{ X int }
type H struct{ P []*T }

// @ ensures res0 == 0
func f() int { p := &T{}; h := H{P: []*T{p, p}}; Set(&h); return p.X }`,
			callee: `func Set(a *H) { a.P[1].X = 7 }`,
		},
		{
			name:  "int_slice",
			field: "ptr_Int",
			caller: `// @ ensures res0 == 0
func f() int { x := 0; w := []*int{&x, &x}; Set(&w); return x }`,
			callee: `func Set(a *[]*int) { *(*a)[1] = 7 }`,
		},
		{
			name:  "defer",
			field: "T_X",
			// The deferred call runs after res0 is read, so the claim must be
			// about the object res0 points at, not the returned scalar.
			caller: `type T struct{ X int }

// @ ensures acc(res0.X) && res0.X == 0
func f() *T { p := &T{}; w := []*T{p, p}; defer Set(&w); return p }`,
			callee: `func Set(a *[]*T) { (*a)[1].X = 7 }`,
		},
		{
			name:  "opaque_arg",
			field: "T_X",
			caller: `type T struct{ X int }

// @ ensures res0 == 0
func f(g func() int) int { p := &T{}; w := []*T{p, p}; Set(&w, g()); return p.X }`,
			callee: `func Set(a *[]*T, n int) { (*a)[1].X = 7 }`,
		},
	}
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
			if !reWideForgetField(c.field).MatchString(vpr) {
				t.Fatalf("no type-wide forget of %s in the emitted Viper:\n%s", c.field, vpr)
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
		})
	}
}
