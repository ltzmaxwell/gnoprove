package main

import (
	"strings"
	"testing"
)

func TestAutoFrameStructReceiverAndSlice(t *testing.T) {
	src := `package p

type Counter struct {
	n     int
	items []int
}

func (c *Counter) Inc() int {
	c.n = c.n + 1
	return c.n
}

func (c *Counter) Push(x int) {
	c.items = append(c.items, x)
}

func SumFirst(xs []int) int {
	if len(xs) == 0 {
		return 0
	}
	return xs[0]
}
`
	orig := autoFrame
	autoFrame = true
	defer func() { autoFrame = orig }()

	vpr, refusals := translateSrc(t, src)
	if len(refusals) > 0 {
		t.Fatalf("unexpected refusals: %v", refusals)
	}
	wantSubstrings := []string{
		"requires c != null ==> acc(c.Counter_n)",
		"ensures  c != null ==> acc(c.Counter_n)",
		"requires c != null ==> acc(c.Counter_items)",
		"acc(c.Counter_items.slice_arr)",
		"requires xs != null ==> acc(xs.slice_arr)",
		"acc(aloc(xs.slice_arr,",
	}
	for _, want := range wantSubstrings {
		if !strings.Contains(vpr, want) {
			t.Errorf("expected Viper output to contain %q, got:\n%s", want, vpr)
		}
	}
}

func TestAutoFrameRespectsExplicitAcc(t *testing.T) {
	src := `package p

type Box struct {
	a int
	b int
}

// @ requires b != null && acc(b.a)
// @ ensures  acc(b.a)
func (b *Box) ReadA() int {
	return b.a
}
`
	orig := autoFrame
	autoFrame = true
	defer func() { autoFrame = orig }()

	vpr, refusals := translateSrc(t, src)
	if len(refusals) > 0 {
		t.Fatalf("unexpected refusals: %v", refusals)
	}
	if strings.Contains(vpr, "acc(b.Box_b)") {
		t.Errorf("auto-frame should not synthesize acc(b.Box_b) when author wrote explicit acc(...), got:\n%s", vpr)
	}
}

func TestAutoFrameOffByDefault(t *testing.T) {
	src := `package p

type Counter struct {
	n int
}

func (c *Counter) Read() int {
	return c.n
}
`
	orig := autoFrame
	autoFrame = false
	defer func() { autoFrame = orig }()

	vpr, refusals := translateSrc(t, src)
	if len(refusals) > 0 {
		t.Fatalf("unexpected refusals: %v", refusals)
	}
	if strings.Contains(vpr, "requires c != null ==> acc(c.Counter_n)") {
		t.Errorf("auto-frame must be off by default, got:\n%s", vpr)
	}
}
