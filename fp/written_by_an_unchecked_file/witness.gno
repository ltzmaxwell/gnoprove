// PKGPATH: gno.land/r/demo/hidname
package hidname

// @ ensures total == old(total)
func X() { bump() }

func other(total int) int { return total }
