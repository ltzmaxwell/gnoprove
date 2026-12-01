// PKGPATH: gno.land/r/gnoprove/realms/chal104/runmethval
package runmethval

import v "gno.land/r/gnoprove/realms/c104methvalv"

// gnoprove proves Entry's ensures res0 == 1.
func main(cur realm) {
	println("Entry", v.Entry())
}

// Output:
// Entry 5
