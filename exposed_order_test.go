package main

import (
	"regexp"
	"strings"
	"testing"
)

const orderSrc = `package order

import "gno.land/p/nt/ufmt/v0"

type In struct{ N int }

type Box struct {
	Val int
	On  bool
	In  *In
	Arr [2]int
}

type Hold struct {
	B  *Box
	P  *int
	In *In
	F  func() int
}

// @ requires true
func (b *Box) Expose(h *Hold) { h.B = b }

// @ requires true
func (b *Box) IsOn() (bool, error) { return b.On && b.In.N > 0, nil }

// @ requires b != nil && reads(b.Val, 1/2) && h != nil && owns(h.B)
func (b *Box) Alias(h *Hold) { c := b; h.B = c }

// @ requires true
func (b *Box) Inner(h *Hold) { h.In = b.In }

// @ requires true
func (b *Box) Lit(h *Hold) { h.F = func() int { return b.Val } }

// @ requires true
func (b *Box) Nested(h *Hold) { b.Expose(h) }

/*@
contract Callback()
  requires true
  ensures  true
@*/

BODY
`

// orderBody translates one function f(p, h, cb) over orderSrc and returns the
// lines that forget s.Val.
func orderBody(t *testing.T, body string) int {
	t.Helper()
	src := strings.Replace(orderSrc, "BODY", "// @ requires cb is Callback\nfunc F(h *Hold, cb func()) int {\n\ts := Box{Val: 1}\n"+body+"\n\treturn s.Val\n}", 1)
	if !strings.Contains(body, "ufmt.") {
		src = strings.Replace(src, "import \"gno.land/p/nt/ufmt/v0\"\n", "", 1)
	}
	vpr, tr := translateOneBlind(t, src)
	if faults := selfCheckWithTranslator(vpr, tr); len(faults) > 0 {
		t.Fatalf("selfCheck faults: %v", faults)
	}
	_, f, ok := strings.Cut(vpr, "\nmethod F(")
	if !ok {
		t.Fatalf("F was not translated: %v", tr.refusals())
	}
	f, _, _ = strings.Cut(f, "\n}\n")
	return len(regexp.MustCompile(`exhale acc\(s_c\.Box_Val`).FindAllString(f, -1))
}

// A receiver that may have left the frame by the time a callback runs is
// forgotten there; one that has not, or cannot, is kept.
func TestReceiverLeakOrder(t *testing.T) {
	for _, c := range []struct {
		name, body string
		forgets    bool
	}{
		{"leak then callback", "\ts.Expose(h)\n\tcb()", true},
		{"alias", "\ts.Alias(h)\n\tcb()", true},
		{"what it points at", "\ts.Inner(h)\n\tcb()", true},
		{"captured", "\ts.Lit(h)\n\tcb()", true},
		{"through another method", "\ts.Nested(h)\n\tcb()", true},
		{"a second leak after", "\ts.Expose(h)\n\tcb()\n\ts.Expose(h)", true},
		{"loop", "\tfor i := 0; i < 2; i++ {\n\t\tcb()\n\t\ts.Expose(h)\n\t}", true},
		{"goto", "\tn := 0\nagain:\n\tcb()\n\ts.Expose(h)\n\tn++\n\tif n < 2 {\n\t\tgoto again\n\t}", true},
		{"defer", "\tdefer func() { cb() }()\n\ts.Expose(h)", true},
		{"in a branch before", "\tif h != nil {\n\t\ts.Expose(h)\n\t}\n\tcb()", true},
		{"callback then leak", "\tcb()\n\ts.Expose(h)", false},
		{"callback in a branch, leak later", "\tif h != nil {\n\t\tcb()\n\t}\n\ts.Expose(h)", false},
		{"only plain reads", "\ton, _ := s.IsOn()\n\t_ = on\n\tcb()", false},
		{"formatting plain values", "\ts.Expose(h)\n\t_ = ufmt.Sprintf(\"%d\", s.Val)", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			if n := orderBody(t, c.body); (n > 0) != c.forgets {
				t.Errorf("s.Val forgotten %d times, want forgotten=%v", n, c.forgets)
			}
		})
	}
}
