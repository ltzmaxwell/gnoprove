package globalias_iface

type A struct{ n int }

var ga = &A{}
var i1 any = ga
var i2 any = ga

// VM: i1 and i2 hold the same pointer, so Bump returns 5. Must not verify.
// @ requires owns(i1.(*A).n) && owns(i2.(*A).n)
// @ ensures res0 == 0
func Bump() int {
	i2.(*A).n = 0
	i1.(*A).n = 5
	return i2.(*A).n
}
