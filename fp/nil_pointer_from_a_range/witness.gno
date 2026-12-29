package nilpointerfromarange

type T struct{ n int }

// @ ensures result
func F() bool {
	var e any
	for _, e = range [1]*T{nil} {
		return e == nil
	}
	return true
}
