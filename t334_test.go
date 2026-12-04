package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestUserVNamesNotDestructor pins T334: a location whose Viper spelling
// happens to contain `_v_` is a real heap field, not an ADT destructor,
// unless the translator's field table says it is a destructor.
func TestUserVNamesNotDestructor(t *testing.T) {
	cases := []struct {
		name string
		src  string
		ok   []string // methods that must verify
		bad  []string // methods that must fail: no permission to what they write
	}{
		{
			name: "a field whose name contains _v_",
			src: "package p\n\ntype T struct{ a_v_b int }\n\n" +
				"// @ requires p != nil\nfunc W(p *T) { p.a_v_b = 1 }\n\n" +
				"// @ requires p != nil\nfunc R(p *T) int { return p.a_v_b }\n",
			ok: []string{"W", "R"},
		},
		{
			name: "a struct type named ..._v",
			src: "package p\n\ntype node_v struct{ a int }\n\n" +
				"// @ requires p != nil\nfunc W(p *node_v) { p.a = 1 }\n\n" +
				"// @ requires p != nil\nfunc R(p *node_v) int { return p.a }\n",
			ok: []string{"W", "R"},
		},
		{
			name: "a field of type node_v",
			src: "package p\n\ntype node_v struct{ X int }\ntype T struct{ a node_v }\n\n" +
				"// @ requires p != nil\nfunc W(p *T) { p.a.X = 1 }\n\n" +
				"// @ requires p != nil\nfunc R(p *T) int { return p.a.X }\n",
			ok: []string{"W", "R"},
		},
		{
			name: "a write with no permission",
			src: "package p\n\ntype T struct{ a_v_b int }\n\n" +
				"func W(p *T) { p.a_v_b = 1 }\n",
			bad: []string{"W"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			vpr, refused := translateSrc(t, c.src)
			if len(refused) > 0 {
				t.Fatalf("refused: %v", refused)
			}
			if testing.Short() {
				t.Skip("skipping live Docker Silicon test in -short mode")
			}
			if exec.Command("docker", "image", "inspect", image).Run() != nil {
				t.Skip("docker or the " + image + " image is not available")
			}
			vp := filepath.Join(t.TempDir(), "p.vpr")
			if err := os.WriteFile(vp, []byte(vpr), 0o644); err != nil {
				t.Fatal(err)
			}
			res := backendRun(vp, "")
			ok := strings.Contains(res.text, "successfully")
			if !ok && !backendReported(res.text) {
				t.Fatalf("backend gave no verdict:\n%s", res.text)
			}
			failed := failedMethods(res.text, vpr)
			for _, m := range c.ok {
				if !ok || failed[m] {
					t.Errorf("%s did not verify:\n%s", m, res.text)
				}
			}
			for _, m := range c.bad {
				if ok || !failed[m] {
					t.Errorf("%s verified without the permission it needs:\n%s", m, res.text)
				}
			}
		})
	}

	// A254: a user struct named map_* is not a map-contents field. Asking
	// for permission to a part of a value is refused, not passed to the
	// backend; a non-empty refusal set is what makes the CLI exit 1.
	t.Run("a struct named map_* read out of a value", func(t *testing.T) {
		src := "package p\n\ntype map_s struct{ n int }\ntype H struct{ in map_s }\n\n" +
			"// @ requires acc(h.in.n)\nfunc F(h H) int { return h.in.n }\n"
		f := filepath.Join(t.TempDir(), "p.gno")
		if err := os.WriteFile(f, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		_, tr, err := translatePackage([]string{f}, false)
		if err != nil {
			t.Fatalf("translate: %v", err)
		}
		refused := tr.refusals()
		out := strings.Join(refused, "\n")
		if len(refused) == 0 {
			t.Fatalf("no refusal, so the CLI would exit 0, want exit 1; output:\n%s", out)
		}
		if !strings.Contains(out, "not a location") {
			t.Errorf("refusal does not say not a location:\n%s", out)
		}
		if strings.Contains(out, "backend crashed") {
			t.Errorf("backend crashed, want a refusal:\n%s", out)
		}
	})
}
