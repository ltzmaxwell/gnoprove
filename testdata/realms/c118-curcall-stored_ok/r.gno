// PKGPATH: gno.land/r/gnoprove/realms/c118stored_okr
// The holder. Whether it calls Foo with its own cur is this realm's code.
package c118stored_okr

type Fooer interface {
	Foo(cur realm)
}

var held Fooer

func Hold(x Fooer) {
	held = x
}
