package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A struct declared in a sibling file with a field v or v_X collides with the
// value encoding just as one declared here does. Every use, value or pointer,
// refuses with that message, and none reaches the self-check as an INTERNAL.
func TestSiblingValueFieldRefuses(t *testing.T) {
	uses := []struct{ name, body string }{
		{"read", "func use(h H1) int { return h.Y }\n"},
		{"pass", "func consume(h H1) { _ = h.Y }\nfunc use(h H1) { consume(h) }\n"},
		{"store", "var g *H1\nfunc use(h H1) { g = &h }\n"},
		{"ptrlit", "func use() { p := &H1{Y: 1}; _ = p }\n"},
		{"new", "func use() { p := new(H1); _ = p }\n"},
		{"emptylit", "func use() { p := &H1{}; _ = p }\n"},
		{"ptrread", "func use(p *H1) int { return p.Y }\n"},
		{"ptrmethod", "func (h *H1) Get() int { return h.Y }\nfunc use(p *H1) int { return p.Get() }\n"},
		{"newread", "func use() int { return new(H1).Y }\n"},
	}
	for _, c := range uses {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			a := "package p\n\ntype H1 struct {\n\tv_X int\n\tY int\n}\n"
			w := "package p\n\n" + c.body
			if err := os.WriteFile(filepath.Join(dir, "a.gno"), []byte(a), 0o644); err != nil {
				t.Fatal(err)
			}
			wPath := filepath.Join(dir, "w.gno")
			if err := os.WriteFile(wPath, []byte(w), 0o644); err != nil {
				t.Fatal(err)
			}
			vpr, tr, err := translatePackage([]string{wPath}, false)
			var b strings.Builder
			exit := 0
			if err != nil {
				fmt.Fprintf(&b, "w.gno: %v\n", err)
				exit = 1
			} else {
				for _, e := range tr.errs { // "N: message", as main prints it
					fmt.Fprintf(&b, "w.gno:%s\n", e)
				}
				fault := false
				if len(tr.errs) == 0 {
					fault = reportFaults(vpr, &b)
				}
				if len(tr.errs) > 0 || fault {
					exit = 1
				}
			}
			out := b.String()
			if exit != 1 {
				t.Fatalf("exit = %d, want 1; output:\n%s", exit, out)
			}
			if !strings.Contains(out, "collides with the H1_v value type") {
				t.Fatalf("no collision refusal in output:\n%s", out)
			}
			for _, bad := range []string{"INTERNAL", "never declares", "panic"} {
				if strings.Contains(out, bad) {
					t.Fatalf("output contains %q:\n%s", bad, out)
				}
			}
		})
	}
}
