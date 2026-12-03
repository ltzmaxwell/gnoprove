// PKGPATH: gno.land/r/demo/chalx
package chalx

func Get(cur realm) realm {
	return cur
}

func Caller(cur realm) bool {
	r := Get(cross(cur))
	return r.IsCurrent()
}

func main(cur realm) {
	println("Caller:", Caller(cur))
	r := Get(cross(cur))
	println("main sees Get result current:", r.IsCurrent())
}

// Output:
// Caller: true
