// PKGPATH: gno.land/r/gnoprove/realms/boxa

// The attacker writes a field of the box V returned: the VM panics with
// "cannot directly modify readonly tainted object", and the write check
// fails here, since nothing says a stamps the box.
package boxa

import v "gno.land/r/gnoprove/realms/boxv"

func Grab(cur realm) {
	b := v.Box()
	b.Bps = 9
}
