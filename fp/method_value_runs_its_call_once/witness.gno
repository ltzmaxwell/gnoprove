// PKGPATH: gno.land/r/demo/mvrc189
package mvrc189

type T struct{ n int }

func (t T) M() {}

var count int

// @ requires count == 0 || count == 1
// @ ensures count == old(count) + 1 && result != nil
// @ nopanic
func mk() *T {
	count++
	return &T{}
}

// @ ensures result == 2
// @ nopanic
func F1() int {
	count = 0
	f := mk().M
	_ = f
	return count
}
