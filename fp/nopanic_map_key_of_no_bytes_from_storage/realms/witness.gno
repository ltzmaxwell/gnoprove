// PKGPATH: gno.land/r/demo/nopanicmapkeyofnobytesfromstorage
package nopanicmapkeyofnobytesfromstorage

import "gno.land/r/demo/oth"

// @ nopanic
func F(cur realm) int {
	m := map[[0]byte]int{}
	return m[oth.Z]
}
