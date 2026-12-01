// PKGPATH: gno.land/r/gnoprove/realms/c117field

// A realm value stored in the field of a package-level struct outlives the
// frame: the VM panics "cannot persist realm value". Refused (T117).
package c117field

type holder struct {
	at realm
}

var saved holder

func Save(cur realm) {
	saved.at = cur
}
