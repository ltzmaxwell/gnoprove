// PKGPATH: gno.land/r/gnoprove/realms/chal110erun/runshadow
package runshadow

import (
	"gno.land/p/gnoland/boards/v0"

	v "gno.land/r/gnoprove/realms/c110eshadow"
)

var mine = &boards.Board{Name: "mine"}

// c110e-shadow: get's local mk holds the holder's hook, not the own mk; get's inferred owned(result) misses it.
func main(cur realm) {
	v.SetHook(cross(cur), func() *boards.Board { return mine })
	v.Write(cross(cur))
	println("write ran: Name", mine.Name)
}

// Error:
// cannot directly modify readonly tainted object (use a method or crossing function): b<VPBlock(1,1)>.Name
