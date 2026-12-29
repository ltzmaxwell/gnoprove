package nilpointerfromamap

type T struct{ n int }

// @ ensures result
func F() bool {
	m := map[int]*T{1: nil}
	var e any
	var ok bool
	e, ok = m[1]
	return ok && e == nil
}
