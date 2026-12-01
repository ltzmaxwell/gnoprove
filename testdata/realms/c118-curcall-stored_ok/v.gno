// PKGPATH: gno.land/r/gnoprove/realms/c118stored_ok
// Handing our crossing-method value to another realm is not refused: whether
// that realm calls it with its own cur is that realm's code.
package c118stored_ok

import r "gno.land/r/gnoprove/realms/c118stored_okr"

type Fooer interface {
	Foo(cur realm)
}

type thing struct{}

func (thing) Foo(cur realm) {}

func Hand(cur realm) {
	r.Hold(thing{})
}
