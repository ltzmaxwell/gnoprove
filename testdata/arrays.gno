package demo

// Go arrays are values: assigning one copies it. They are modelled as Viper
// sequences, so a copy is a copy and an element write is a sequence update.

// @ requires 0 <= i && i < 4
// @ ensures  res == a[i]
func get(a [4]uint64, i int) (res uint64) {
	return a[i]
}

// @ requires 0 <= i && i < 4
// @ ensures  res[i] == v
// @ ensures  forall j int :: {res[j]} 0 <= j && j < 4 && j != i ==> res[j] == a[j]
func set(a [4]uint64, i int, v uint64) (res [4]uint64) {
	a[i] = v
	return a
}

// The caller's array is untouched, because the parameter was a copy.
// @ ensures  len(a) == 4
// @ ensures  res == a[0]
func setThenReadCaller(a [4]uint64) (res uint64) {
	b := set(a, 0, 7)
	_ = b
	return a[0]
}

// A Viper sequence is a value, so an array element is not a location:
// the whole array is reassigned with one element replaced. That holds
// for a simultaneous assignment too, which is where it was missed.
// @ requires 0 <= i && i < 4 && 0 <= j && j < 4 && i != j
// @ ensures  res[i] == old(a[j]) && res[j] == old(a[i])
func swapElements(a [4]uint64, i int, j int) (res [4]uint64) {
	a[i], a[j] = a[j], a[i]
	return a
}

// Gno lets a method ignore its receiver; Viper has no anonymous
// parameter, so it gets a name the body cannot refer to.
type Tag struct{ n int }

// @ ensures res0 == 7
func (Tag) constant() int { return 7 }
