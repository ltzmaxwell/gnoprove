// PKGPATH: gno.land/r/gnoprove/realms/c117closure

// A closure that captures a realm value and is itself stored in package
// state carries the value out of its frame: "cannot persist realm value".
// Refused (T117).
package c117closure

var saved func() realm

func Save(cur realm) {
	saved = func() realm {
		return cur
	}
}
