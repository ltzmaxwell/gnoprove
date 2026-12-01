package box

import (
	"testing"
	"time"
)

// TestBoxesAreExact runs testdata/boxexact.gno's claims, and the negation
// of boxint.gno's, typednil.gno's and boxkinds.gno's, on the VM.
func TestBoxesAreExact(t *testing.T) {
	if !(any(int64(1)) != any(1)) {
		t.Error("any(int64(1)) == any(1)")
	}
	if any(int64(1)).(int64) != 1 {
		t.Error("any(int64(1)).(int64) != 1")
	}
	if _, ok := any(int64(1)).(int); ok {
		t.Error("any(int64(1)).(int) passed")
	}
	if any(time.Duration(5)).(time.Duration) != 5 {
		t.Error("any(time.Duration(5)).(time.Duration) != 5")
	}
	if _, ok := any(time.Duration(5)).(int64); ok {
		t.Error("any(time.Duration(5)).(int64) passed")
	}
	if _, ok := any(uint64(1)).(int); ok {
		t.Error("any(uint64(1)).(int) passed")
	}
	if any(uint64(7)) != any(uint64(7)) {
		t.Error("any(uint64(7)) != any(uint64(7))")
	}
	if _, ok := any(Addr("g1")).(string); ok {
		t.Error("any(Addr).(string) passed")
	}
}

func TestTypedNil(t *testing.T) {
	var p *T = nil
	var x any = p
	if x == nil {
		t.Error("any((*T)(nil)) == nil")
	}
	if x.(*T) != nil {
		t.Error("any((*T)(nil)).(*T) != nil")
	}
	if x != any(p) {
		t.Error("x != any(p)")
	}
	q := &T{n: 1}
	if r, ok := any(q).(*T); !ok || r != q {
		t.Error("a live *T does not come back")
	}
}

func TestPointerApartFromValue(t *testing.T) {
	if _, ok := any(T{n: 1}).(*T); ok {
		t.Error("any(T{}).(*T) passed")
	}
	if _, ok := any(&T{n: 1}).(Stringer); !ok {
		t.Error("any(&T{}).(Stringer) failed: *T implements it")
	}
}
