// PKGPATH: gno.land/r/gnoprove/realms/t199realmctxpure
// T199: a pure function takes no ghost top, so a realm-context model function
// in its clause has no frame to read and is refused rather than emitted with
// an unbound variable.
package t199realmctxpure

// @ use "std/realm"

// @ pure
// @ requires currentRealm() == currentRealm()
func Where() bool { return true }
