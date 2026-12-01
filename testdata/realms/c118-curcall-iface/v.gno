// PKGPATH: gno.land/r/gnoprove/realms/c118iface
// The interface may hold another realm's object: unknown, so refused.
package c118iface

type Fooer interface {
	Foo(cur realm)
}

func Call(cur realm, f Fooer) {
	f.Foo(cur)
}
