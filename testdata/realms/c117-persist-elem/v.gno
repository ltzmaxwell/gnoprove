// PKGPATH: gno.land/r/gnoprove/realms/c117elem

// A realm value stored in an element of a package-level array outlives the
// frame: the VM panics "cannot persist realm value". Refused (T117).
package c117elem

var saved [4]realm

func Save(cur realm) {
	saved[0] = cur
}
