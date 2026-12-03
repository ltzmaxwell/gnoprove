// PKGPATH: gno.land/r/demo/chaly
package chaly

func Get2(cur realm) realm {
	return cur
}

func Caller2(cur realm) bool {
	r := Get2(cross(cur))
	return r.IsCurrent()
}

func Caller3(cur realm) bool {
	r := Get2(cross(cur))
	return r == cur
}

func main(cur realm) {
	println("Caller2:", Caller2(cur))
	println("Caller3:", Caller3(cur))
}

// Output:
// Caller2: true
// Caller3: true
