// PKGPATH: gno.land/r/gnoprove/realms/c118storedr
// A stored interface value is given a crossing method from this realm.
package c118storedr

type thing struct{}

func (thing) Foo(cur realm) {}

func New() *thing {
	return &thing{}
}
