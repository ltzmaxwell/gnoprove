package main

import (
	"strings"
	"testing"
)

// TestPartOfABoxedField: a.b.c.x = v stores in a.b.c when a.b is an object of
// its own, not a whole new a.b, which its field cannot hold.
func TestPartOfABoxedField(t *testing.T) {
	out, errs := translateSrc(t, `package p

type C struct{ x, y int }

type B struct {
	c C
	n int
}

type A struct{ b B }

func peek(a *A) *B { return &a.b }

func set(a *A) { a.b.c.x = 3 }

func local() int {
	b := B{C{1, 2}, 5}
	p := &b
	b.c.y = 9
	return p.c.y
}
`)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	for _, want := range []string{
		"a.A_b.B_c := C_v_mk(3, a.A_b.B_c.C_v_y)",
		"b_c.B_c := C_v_mk(b_c.B_c.C_v_x, 9)",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in\n%s", want, out)
		}
	}
}
