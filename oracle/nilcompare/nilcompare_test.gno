package nilcompare

import "testing"

type T struct{ x int }

func panics(f func()) (p bool) {
	defer func() {
		if recover() != nil {
			p = true
		}
	}()
	f()
	return
}

// TestNilShape is the VM side of gnoprove's nil rule: v != nil and nil == v
// on an interface; an uncomparable dynamic value (a slice) does not panic.
func TestNilShape(t *testing.T) {
	var p *T
	var s []int
	var m map[string]int
	var f func()
	var e error
	held := []any{p, s, m, f, []int{1}, map[string]int{"a": 1}, 1, "x", T{}}
	for i, v := range held {
		if panics(func() { _ = v != nil }) || panics(func() { _ = nil == v }) {
			t.Errorf("sample %d: comparing with nil panics", i)
		}
		if v == nil || !(v != nil) {
			t.Errorf("sample %d: a typed nil or value inside an interface is nil", i)
		}
	}
	var none any
	if none != nil || e != nil {
		t.Errorf("the nil interface is not nil")
	}
	// The comparison the rule still refuses: two interfaces, one a slice.
	var a, b any = []int{1}, []int{2}
	if !panics(func() { _ = a == b }) {
		t.Errorf("comparing two slices in interfaces did not panic")
	}
}
