package addrset_set

import (
	"testing"

	maddrset "gno.land/p/moul/addrset/v0"
	naddrset "gno.land/p/nt/addrset/v0"
)

var addrs = []address{"g1a", "g1b", "g1zz", ""}

// set is the API both packages share.
type set interface {
	Add(address) bool
	Remove(address) bool
	Has(address) bool
	Size() int
}

// members walks s: amember and asize as the sample addresses see them.
func members(s set) ([]bool, int) {
	m := make([]bool, len(addrs))
	for i, a := range addrs {
		m[i] = s.Has(a)
	}
	return m, s.Size()
}

func sets() []set {
	var out []set
	for _, seed := range [][]address{{}, {"g1a"}, {"g1a", "g1b", "g1zz"}} {
		m, n := &maddrset.Set{}, &naddrset.Set{}
		for _, a := range seed {
			m.Add(a)
			n.Add(a)
		}
		out = append(out, set(m), set(n))
	}
	return out
}

func othersKept(s set, addr address, old []bool) bool {
	for i, a := range addrs {
		if a != addr && s.Has(a) != old[i] {
			return false
		}
	}
	return true
}

func ite(c bool) int {
	if c {
		return 1
	}
	return 0
}

func TestClausesHoldOnTheMachine(t *testing.T) {
	for _, addr := range addrs {
		for _, s := range sets() {
			old, size := members(s)
			was := s.Has(addr)
			// assume func (s *addrset.Set) Add(addr address) bool
			//   requires acc(ASet(s))
			//   ensures  acc(ASet(s))
			//   ensures  amember(s, addr) && result == !old(amember(s, addr))
			//   ensures  forall b address :: {amember(s, b)} b != addr ==> amember(s, b) == old(amember(s, b))
			//   ensures  asize(s) == old(asize(s)) + ite(result, 1, 0)
			if r := s.Add(addr); !s.Has(addr) || r != !was || !othersKept(s, addr, old) || s.Size() != size+ite(r) {
				t.Errorf("Add(%q) on %T", addr, s)
			}
		}
		for _, s := range sets() {
			old, size := members(s)
			was := s.Has(addr)
			// assume func (s *addrset.Set) Remove(addr address) bool
			//   requires acc(ASet(s))
			//   ensures  acc(ASet(s))
			//   ensures  !amember(s, addr) && result == old(amember(s, addr))
			//   ensures  forall b address :: {amember(s, b)} b != addr ==> amember(s, b) == old(amember(s, b))
			//   ensures  asize(s) == old(asize(s)) - ite(result, 1, 0)
			if r := s.Remove(addr); s.Has(addr) || r != was || !othersKept(s, addr, old) || s.Size() != size-ite(r) {
				t.Errorf("Remove(%q) on %T", addr, s)
			}
		}
		for _, s := range sets() {
			old, size := members(s)
			// assume pure func (s *addrset.Set) Has(addr address) bool
			//   requires acc(ASet(s), wildcard)
			//   ensures  result == amember(s, addr)
			if r := s.Has(addr); !othersKept(s, "\x00", old) || s.Size() != size || (r && !contains(s, addr)) || (!r && contains(s, addr)) {
				t.Errorf("Has(%q) on %T", addr, s)
			}
		}
	}
	for _, s := range sets() {
		// assume pure func (s *addrset.Set) Size() int
		//   requires acc(ASet(s), wildcard)
		//   ensures  result == asize(s)
		if n := s.Size(); n != walked(s) || n < 0 {
			t.Errorf("Size() = %d on %T, walked %d", n, s, walked(s))
		}
	}
}

// contains and walked iterate the set itself, independent of Has and Size.
func contains(s set, a address) bool {
	found := false
	iter(s, func(x address) {
		if x == a {
			found = true
		}
	})
	return found
}

func walked(s set) int {
	n := 0
	iter(s, func(address) { n++ })
	return n
}

func iter(s set, f func(address)) {
	switch v := s.(type) {
	case *maddrset.Set:
		v.IterateByOffset(0, 1000, func(a address) bool { f(a); return false })
	case *naddrset.Set:
		v.IterateByOffset(0, 1000, func(a address) bool { f(a); return false })
	}
}

// A zero Set is a set holding nothing: what a realm's `var s = addrset.Set{}`
// starts as, so ASet on it is a genesis premise this test states.
// zero value: ASet
func TestZeroSetHoldsNothing(t *testing.T) {
	var s maddrset.Set
	var n naddrset.Set
	for _, a := range addrs {
		if n.Has(a) || n.Size() != 0 {
			t.Errorf("zero p/nt Set holds %q", a)
		}
		if s.Has(a) {
			t.Errorf("zero Set holds %q", a)
		}
	}
	if s.Size() != 0 {
		t.Errorf("zero Set has size %d", s.Size())
	}
	if !s.Add("g1a") || !s.Has("g1a") || s.Size() != 1 {
		t.Error("zero Set is not usable")
	}
}

func asize(s set) int { return walked(s) }

// pure func asize(s *addrset.Set) int
//   ensures  result >= 0
func TestAsize(t *testing.T) {
	if n := asize(sets()[0]); n != 0 {
		t.Errorf("an empty set has size %d", n)
	}
	for _, s := range sets() {
		if n := asize(s); n < 0 || n != s.Size() {
			t.Errorf("a walk visits %d addresses of %T, Size() = %d", n, s, s.Size())
		}
	}
}
