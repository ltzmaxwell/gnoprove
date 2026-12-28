package main

import (
	"strings"
	"testing"
)

// TestWalkRunsItsCallback: a library that takes a callback may have run it, so
// what the callback writes is forgotten after the call.
func TestWalkRunsItsCallback(t *testing.T) {
	const head = "// PKGPATH: gno.land/r/demo/w\npackage w\n\nimport \"gno.land/p/nt/avl/v0\"\n\nvar total int\n\nfunc other() {}\n\n"
	for name, c := range map[string]struct {
		call string
		ran  bool
	}{
		"iterate":  {`t.Iterate("", "", func(k string, v any) bool { total++; return false })`, true},
		"reverse":  {`t.ReverseIterate("", "", func(k string, v any) bool { total++; return false })`, true},
		"offset":   {`t.IterateByOffset(0, 9, func(k string, v any) bool { total++; return false })`, true},
		"deferred": {`defer t.Iterate("", "", func(k string, v any) bool { total++; return false })`, true},
		"no walk":  {`_ = t.Size()`, false},
	} {
		vpr, errs := translateSrc(t, head+"func Run() int {\n\tt := avl.NewTree()\n\tt.Set(\"a\", int64(1))\n\t"+c.call+"\n\treturn total\n}\n")
		f := extractVprMethod(t, vpr, "Run")
		_, stub, _ := strings.Cut(f, "\n  ran_") // or, deferred, in a branch
		if stub == "" {
			_, stub, _ = strings.Cut(f, "    ran_")
		}
		stub, _, _ = strings.Cut(stub, "(")
		if got := stub != ""; got != c.ran || len(errs) > 0 {
			t.Errorf("%s: forgets what the callback writes: %v, want %v: %v\n%s", name, got, c.ran, errs, f)
		} else if got && !strings.Contains(extractVprMethodHead(vpr, "ran_"+stub), "ensures  acc(globals().glob_total)") {
			t.Errorf("%s: ran_%s does not give total back changed", name, stub)
		}
	}
}

// extractVprMethodHead is the declaration of a method that has no body.
func extractVprMethodHead(vpr, name string) string {
	_, rest, _ := strings.Cut(vpr, "method "+name+"(")
	head, _, _ := strings.Cut(rest, "\nmethod ")
	return head
}

// TestWalkGivesTreeUpFirst: a tree held in a struct is given up while the
// field it sits in can still be read, so the walk hands it back.
func TestWalkGivesTreeUpFirst(t *testing.T) {
	vpr, errs := translateSrc(t, `// PKGPATH: gno.land/p/demo/walk
package walk

import "gno.land/p/nt/bptree/v0"

// @ use "bptree/set"

type Set struct{ tree bptree.BPTree }

// @ requires s != nil && cb != nil && reads(s.tree, 1/4) && s.tree != nil && acc(BSetTree(s.tree), 1/2)
// @ ensures  reads(s.tree, 1/4) && acc(BSetTree(s.tree), 1/2)
func (s *Set) Walk(cb func(k string) bool) {
	s.tree.IterateByOffset(0, 9, func(k string, _ any) bool { return cb(k) })
}
`)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	body := extractVprMethod(t, vpr, "Set_Walk")
	tree, field := strings.Index(body, "exhale acc(BSetTree("), strings.Index(body, "exhale forall hr0")
	if tree < 0 || field < 0 || tree > field {
		t.Errorf("the tree is given up at %d, its field at %d:\n%s", tree, field, body)
	}
}
