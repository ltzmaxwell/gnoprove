package main

import (
	"strings"
	"testing"
)

// TestStrLemmaCiteRefusals: a lemma word names its arity, and every argument
// must be a string; neither mistake is translated as a bare Viper call.
func TestStrLemmaCiteRefusals(t *testing.T) {
	for _, c := range []struct{ name, decl, want string }{
		{"irrefl-arity", "// @ ensures strLtIrreflF(a, b)\nfunc f(a, b string) bool { return true }",
			"strLtIrreflF takes one string argument"},
		{"trans-kind", "// @ ensures strLtTransF(n, a, b)\nfunc f(n int, a, b string) bool { return true }",
			"strLtTransF takes string arguments"},
		{"total-arity", "// @ ensures strLtTotalF(a)\nfunc f(a string) bool { return true }",
			"strLtTotalF takes two string arguments"},
		{"total-kind", "// @ ensures strLtTotalF(a, n)\nfunc f(a string, n int) bool { return true }",
			"strLtTotalF takes string arguments"},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, refused := translateSrc(t, "package p\n\n"+c.decl+"\n")
			for _, r := range refused {
				if strings.Contains(r, c.want) {
					return
				}
			}
			t.Errorf("want a refusal holding %q, got %v", c.want, refused)
		})
	}
}
