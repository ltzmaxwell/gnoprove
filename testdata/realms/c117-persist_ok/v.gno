// PKGPATH: gno.land/r/gnoprove/realms/c117ok

// A realm value held in a local and passed down stays in the frame: the VM
// accepts it, so the model must translate it (T117).
package c117ok

func take(r realm) realm {
	return r
}

func Hold(cur realm) realm {
	r := cur
	return take(r)
}
