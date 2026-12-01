package demo

// A Gno map is a reference, so it is a header over Viper's own Map rather
// than a value: two variables can name the same one. Reading a missing key
// is where the two disagree -- Gno gives the zero value, Viper refuses the
// read -- so an index goes through a test rather than straight in.

// @ ensures acc(res) && len(res) == 0
func empty() (res map[string]int) {
	return make(map[string]int)
}

// @ ensures acc(res) && len(res) == 1
// @ ensures res["a"] == 1
func one() (res map[string]int) {
	m := make(map[string]int)
	m["a"] = 1
	return m
}

// Gno's answer for a key that is not there is the zero value, not a fault.
// @ ensures res0 == 0
func missing() int {
	m := make(map[string]int)
	return m["k"]
}

// @ requires acc(m)
// @ ensures  acc(m) && res0 == len(m)
func size(m map[string]int) int {
	return len(m)
}

// Two names for one map: writing through one is visible through the other.
// @ ensures res0 == 7
func aliases() int {
	m := make(map[string]int)
	n := m
	n["k"] = 7
	return m["k"]
}

// A literal fills the map one entry at a time; a key nobody set still
// reads as the zero value.
// @ ensures acc(res) && len(res) == 2
// @ ensures res["a"] == 1 && res["b"] == 2 && res["z"] == 0
func fromLiteral() (res map[string]int) {
	return map[string]int{"a": 1, "b": 2}
}

// Walking a map. Go leaves the order unspecified, so the keys come from an
// uninterpreted enumeration and whatever is proved has to hold for any
// order -- which is the promise Go makes. The map's own permission has to
// be carried in the invariant, as for any loop that touches the heap. n is
// not bounded: it wraps after 2^63 turns, and the turn index has no name.
// @ requires acc(m)
// @ ensures  acc(m)
func countKeys(m map[string]int) int {
	n := 0
	// @ invariant acc(m)
	for range m {
		n = n + 1
	}
	return n
}

// Every key the walk hands out is a key of the map.
// @ requires acc(m)
// @ ensures  acc(m)
func keysAreKeys(m map[string]int) {
	// @ invariant acc(m)
	for k := range m {
		// @raw assert k in domain(m.map_Str_Int)
		_ = k
	}
}

// v, ok := m[k]: the read already gives Go's zero value for a key that is
// not there, and the second result says which of the two happened.
// @ requires acc(m)
// @ ensures  acc(m)
// @ ensures  res1 == has(m, k)
// @ ensures  res1 ==> res0 == m[k]
// @ ensures  !res1 ==> res0 == 0
func lookup(m map[string]int, k string) (res0 int, res1 bool) {
	v, ok := m[k]
	return v, ok
}
