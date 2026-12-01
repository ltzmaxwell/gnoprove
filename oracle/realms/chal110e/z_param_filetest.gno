// PKGPATH: gno.land/r/gnoprove/realms/chal110erun/runparam
package runparam

import (
	"gno.land/p/gnoland/boards/v0"

	v "gno.land/r/gnoprove/realms/c110eparam"
)

var mine = &boards.Board{Name: "mine"}

// c110e-param: Put's parameter shadows the package variable own; get's inferred owned(result) misses the holder's board.
func main(cur realm) {
	v.Put(cross(cur), mine)
	v.Write(cross(cur))
	println("write ran: Name", mine.Name)
}

// Error:
// cannot directly modify readonly tainted object (use a method or crossing function): b<VPBlock(1,1)>.Name
