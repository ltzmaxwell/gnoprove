// PKGPATH: gno.land/r/demo/ssnt
package ssnt

// @ ensures result >= 5
func Loop() int {
	k := 1
	i := +(1 << k)
	for i < 5 {
		i++
	}
	return i
}
