package main

import (
	"strings"
	"testing"
)

// An array literal over longArray elements is a helper stating each element;
// one at the limit stays an inline Seq, and a non-constant element is passed in.
func TestLongArrayLiteral(t *testing.T) {
	vpr, tr := translateIn(t, map[string]string{
		"a.gno": "package demo\n\nfunc Small() [16]int { return [16]int{1, 2} }\n\n" +
			"func Big(v int) [17]int { return [17]int{1, 2, 16: v} }\n",
	}, "a.gno")
	if got := tr.refusals(); len(got) > 0 {
		t.Fatalf("refused: %v", got)
	}
	if !strings.Contains(vpr, "Seq(1, 2, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0)") {
		t.Errorf("the 16-element literal is not inline:\n%s", vpr)
	}
	for _, want := range []string{"(e16: Int): Seq[Int]", "ensures |result| == 17", "ensures result[1] == 2", "ensures result[16] == e16", "(v)"} {
		if !strings.Contains(vpr, want) {
			t.Errorf("the 17-element literal's helper lacks %q", want)
		}
	}
}
