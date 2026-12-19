package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// t337Case is one use of a struct declared in a sibling file. refuse means
// the use may refuse with the collision text; the rest must verify.
type t337Case struct {
	name   string
	box    string
	use    string
	refuse bool
}

const t337BoxV = "package p\n\ntype Box struct {\n\tv int\n\tY int\n}\n"

func t337Run(t *testing.T, bin, cache, box, use string) (int, string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "box.gno"), []byte(box), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "use.gno"), []byte(use), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bin, "-verify", "-vacuity", "use.gno")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GNOPROVE_CACHE="+cache)
	out, err := cmd.CombinedOutput()
	exit := 0
	if err != nil {
		ee, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatalf("running the translator: %v\n%s", err, out)
		}
		exit = ee.ExitCode()
	}
	text := string(out)
	for _, bad := range []string{"INTERNAL", "never declares", "panic"} {
		if strings.Contains(text, bad) {
			t.Errorf("output contains %q:\n%s", bad, text)
		}
	}
	return exit, text
}

// TestSiblingVFieldUses: a sibling struct with a plain v field may refuse
// every heap use with the collision text or translate and verify; a value
// use and a pointer that only meets nil translate. No shape reaches INTERNAL.
func TestSiblingVFieldUses(t *testing.T) {
	requireProver(t)
	bin := filepath.Join(t.TempDir(), "gnoprove")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	cache := filepath.Join(os.TempDir(), "gnoprove-t337-verdicts")

	boxG := t337BoxV + "\nvar G *Box\n"
	boxM := t337BoxV + "\nfunc (b *Box) Get() int {\n\treturn b.Y\n}\n"
	boxS := t337BoxV + "\nfunc (b *Box) Set() {\n\tb.Y = 1\n}\n"
	boxW := t337BoxV + "\ntype W struct {\n\t*Box\n\tZ int\n}\n"

	cases := []t337Case{
		// F1: a field promoted through an embedded *Box.
		{"f1 promoted read Y", boxW, "package p\n\nfunc F(w W) int {\n\tif w.Box == nil {\n\t\treturn 0\n\t}\n\treturn w.Y\n}\n", true},
		{"f1 promoted read v", boxW, "package p\n\nfunc F(w W) int {\n\tif w.Box == nil {\n\t\treturn 0\n\t}\n\treturn w.v\n}\n", true},
		// F2: a store through a dereference.
		{"f2 store elem", t337BoxV, "package p\n\nfunc F(s []*Box) {\n\tif len(s) == 0 || s[0] == nil {\n\t\treturn\n\t}\n\t*s[0] = Box{}\n}\n", true},
		{"f2 store p", t337BoxV, "package p\n\nfunc F(p *Box) {\n\tif p == nil {\n\t\treturn\n\t}\n\t*p = Box{}\n}\n", true},
		{"f2 return p", t337BoxV, "package p\n\nfunc F(p *Box) Box {\n\tif p == nil {\n\t\treturn Box{}\n\t}\n\treturn *p\n}\n", true},
		{"f2 local p", t337BoxV, "package p\n\nfunc F(p *Box) {\n\tif p == nil {\n\t\treturn\n\t}\n\tb := *p\n\t_ = b\n}\n", true},
		{"f2 write field", t337BoxV, "package p\n\nfunc F(p *Box) int {\n\tif p == nil {\n\t\treturn 0\n\t}\n\tp.Y = 1\n\treturn p.Y\n}\n", true},
		{"f2 sibling pointer method", boxS, "package p\n\nfunc F(b Box) {\n\tb.Set()\n}\n", true},
		// F3: &b of a value puts its fields on the heap.
		{"f3 any", t337BoxV, "package p\n\nfunc F(b Box) any {\n\treturn &b\n}\n", true},
		{"f3 nil compare", t337BoxV, "package p\n\nfunc F(b Box) bool {\n\treturn &b != nil\n}\n", true},
		{"f3 element", t337BoxV, "package p\n\nfunc F(b Box, s []*Box) {\n\tif len(s) > 0 {\n\t\ts[0] = &b\n\t}\n}\n", true},
		{"f3 global", boxG, "package p\n\nfunc F(b Box) {\n\tG = &b\n}\n", true},
		{"f3 implicit address", boxM, "package p\n\nfunc F(b Box) int {\n\treturn b.Get()\n}\n", true},
		// F4: a pointer that only meets nil never needs heap fields.
		{"f4 var nil", t337BoxV, "package p\n\nfunc F() bool {\n\tvar p *Box\n\treturn p == nil\n}\n", false},
		{"f4 param nil", t337BoxV, "package p\n\nfunc F(p *Box) bool {\n\treturn p != nil\n}\n", false},
		{"f4 field nil", t337BoxV, "package p\n\ntype W struct {\n\tp *Box\n}\n\nfunc F(w W) bool {\n\treturn w.p == nil\n}\n", false},
		// A contract that reads a heap field must refuse, not emit an
		// undeclared Box_Y and reach the self-check as an INTERNAL.
		{"contract requires field", t337BoxV, "package p\n\n// @ requires p != nil\n// @ requires p.Y == 1\nfunc F(p *Box) bool {\n\treturn p != nil\n}\n", true},
		{"contract ensures field", t337BoxV, "package p\n\n// @ ensures res0 == p.Y\nfunc F(p *Box) bool {\n\treturn p != nil\n}\n", true},
		// Value uses never name a heap field, so they translate as on base.
		{"value uses", t337BoxV, "package p\n\nfunc ReadY(b Box) int {\n\treturn b.Y\n}\n\nfunc ReadV(b Box) int {\n\treturn b.v\n}\n\nfunc Consume(b Box) int {\n\treturn b.Y\n}\n\nfunc Pass(b Box) int {\n\treturn Consume(b)\n}\n\nfunc Ret(b Box) Box {\n\treturn b\n}\n\nfunc Lit() int {\n\tb := Box{}\n\treturn b.Y\n}\n", false},
	}
	mustCollide := map[string]bool{
		"contract requires field": true,
		"contract ensures field":  true,
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			exit, out := t337Run(t, bin, cache, c.box, c.use)
			// A native run (GNOPROVE_LOCAL=1) is experimental, so its full pass
			// is worded "experimental check passed", not "verified".
			verified := strings.Contains(out, "verified ") || strings.Contains(out, "experimental check passed: ")
			if mustCollide[c.name] {
				if exit != 1 || !strings.Contains(out, "collides with the") {
					t.Fatalf("exit %d, want the collision refusal:\n%s", exit, out)
				}
				return
			}
			if c.refuse {
				if (exit == 1 && strings.Contains(out, "collides with the")) || (exit == 0 && verified) {
					return
				}
				t.Fatalf("exit %d, want a collision refusal or a verified run:\n%s", exit, out)
			}
			if exit != 0 || !verified {
				t.Fatalf("exit %d, want the run to verify:\n%s", exit, out)
			}
		})
	}
}
