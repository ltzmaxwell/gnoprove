package typetestunderanifinarequires

type T struct{ x int }

/*@
pure func keeps(b bool, t T, v any) bool { t == ite(b, t, v.(T)) }
@*/

// Without b, v holds t.
//
// @ requires keeps(b, t, v)
// @ ensures  result
func Holds(b bool, t T, v any) bool {
	_, ok := v.(T)
	return ok
}

// keeps(true, t, nil) says t == t, so this promise is false.
//
// @ ensures !keeps(true, t, nil)
func Never(t T) {}
