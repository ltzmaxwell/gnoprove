// PKGPATH: gno.land/r/gnoprove/realms/c104libstorec1

// C1: runs whatever a third realm left in it. Not proved.
package c104libstorec1

var Hook func()

func SetHook(f func()) {
	Hook = f
}

func Run() {
	if Hook != nil {
		Hook()
	}
}
