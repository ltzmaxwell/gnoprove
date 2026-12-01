package w

// Foreign functions that write through alias shapes the caller can hand them.
type T struct {
	X int
}

type Holder struct {
	P *T
}

type SH struct {
	S []int
}

type MH struct {
	M map[string]int
}

// pointer to map
func SetMapPtr(pm *map[string]int) { (*pm)["k"] = 7 }

// struct value with map field
func SetViaMapHolder(v MH) { v.M["k"] = 7 }

// any holding slice
func SetIfaceSlice(x any) { x.([]int)[0] = 7 }

// any holding map
func SetIfaceMap(x any) { x.(map[string]int)["k"] = 7 }

// any holding struct with pointer field
func SetIfaceHolder(x any) { x.(Holder).P.X = 7 }

// slice of maps
func SetSliceOfMaps(s []map[string]int) { s[0]["k"] = 7 }

// map of maps
func SetMapOfMaps(m map[string]map[string]int) { m["outer"]["k"] = 7 }

// map with struct values
func SetMapOfHolders(m map[string]Holder) { m["k"].P.X = 7 }

// slice of structs
func SetSliceOfHolders(s []Holder) { s[0].P.X = 7 }

// map with slice values
func SetMapOfSlices(m map[string][]int) { m["k"][0] = 7 }

// array of pointers
func SetArrayOfPtrs(a [2]*T) { a[0].X = 7 }

// slice of slices
func SetSliceOfSlices(s [][]int) { s[0][0] = 7 }

// named struct wrapping a pointer field
type Named Holder

func SetNamed(v Named) { v.P.X = 7 }

// value receiver holding a slice-of-maps field
type Deep struct {
	S []map[string]int
}

func (v Deep) WriteDeep() { v.S[0]["k"] = 7 }
