// PKGPATH: gno.land/r/gnoprove/realms/c117var

// A realm value is tied to the frame it came from: the VM panics "cannot
// persist realm value" when one is stored in package state. Refused (T117).
package c117var

var saved realm

func Save(cur realm) {
	saved = cur
}
