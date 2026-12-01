// PKGPATH: gno.land/r/gnoprove/realms/c118stored
// A stored interface value that may be another realm's object: we call it
// with our own cur, so the call site is ours and the VM refuses it.
package c118stored

import r "gno.land/r/gnoprove/realms/c118storedr"

type Fooer interface {
	Foo(cur realm)
}

var f Fooer

func init() {
	f = r.New()
}

func Call(cur realm) {
	f.Foo(cur)
}
