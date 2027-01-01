// PKGPATH: gno.land/r/demo/constanthandsoveritsmethods
package constanthandsoveritsmethods

// @ invariant a == b
var a, b int

type T int

const X T = 1

func (T) Error() string {
	a++
	if a > 0 {
		panic("x")
	}
	b++
	return ""
}

// @ ensures result == 0
func F(cur realm, g func(any)) int {
	g(X)
	return a - b
}
