// PKGPATH: gno.land/r/demo/typeswitch_name_is_function
package typeswitch_name_is_function

func g() int { return 1 }

// F's switch names the function x holds, which may be nil; the h below it is another variable.
// @ ensures !result
func F(x any, c bool) bool {
	switch h := x.(type) {
	case func() int:
		return h == nil
	}
	if c {
		h := g
		return h == nil
	}
	return false
}
