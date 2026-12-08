package main

import (
	"strings"
	"testing"
)

// TestUndeclaredFieldsChain: every link of a selector chain is a field read,
// not only the one the scan happens to consume first. A text with `field f`
// declared must still report the undeclared tail after an `f`, and must not
// read `..` ranges or decimal points as fields.
func TestUndeclaredFieldsChain(t *testing.T) {
	const decl = "field f: Ref\n"
	cases := []struct {
		name string
		vpr  string
		want []string
	}{
		{"one link", "method m(x: Ref) {\n\tx.f.g\n}\n", []string{"g"}},
		{"many links", "method m(x: Ref) {\n\tx.f.f.f.g\n}\n", []string{"g"}},
		{"after call", "method m(x: Ref) {\n\tacc(old(x).f.g)\n}\n", []string{"g"}},
		{"after index", "method m(s: Seq[Ref]) {\n\ts[a..b].g\n}\n", []string{"g"}},
		{"declared chain", "method m(x: Ref) {\n\tx.f.f\n}\n", nil},
		{"index declared", "method m(s: Seq[Ref]) {\n\ts[0..x.f]\n}\n", nil},
		{"res0 selector", "method m(res0: Ref) {\n\tres0.g\n}\n", []string{"g"}},
		{"hr0 selector", "method m(hr0: Ref) {\n\thr0.g\n}\n", []string{"g"}},
		{"chain after digit word", "method m(x: Ref) {\n\tx.f.g1.h\n}\n", []string{"g1", "h"}},
		{"decimal", "method m() {\n\t1.5\n}\n", nil},
		{"range", "method m() {\n\t..\n}\n", nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := undeclaredFields(decl + c.vpr)
			if strings.Join(got, ",") != strings.Join(c.want, ",") {
				t.Fatalf("undeclaredFields = %v, want %v", got, c.want)
			}
		})
	}
}
