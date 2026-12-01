// PKGPATH: gno.land/r/gnoprove/realms/chalinit/run
package run

import v "gno.land/r/gnoprove/realms/chalinitv"

func main(cur realm) {
	println("seen at init's assert", v.Seen())
}

// Output:
// seen at init's assert 0
