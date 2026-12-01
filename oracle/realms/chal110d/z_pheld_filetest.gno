// PKGPATH: gno.land/r/gnoprove/realms/chal110drun/runpheld
package runpheld

import (
	"gno.land/p/gnoland/boards/v0"

	v "gno.land/r/gnoprove/realms/c110dpheld"
)

var mine = &boards.Board{Name: "mine"}

// c110d-pheld: a holder of the handed-out /p/ post sets its board (borrow rule #2); get's inferred owned(result) misses it.
func main(cur realm) {
	v.Post0().SetBoard(mine)
	v.Write(cross(cur))
	println("write ran: Name", mine.Name)
}

// Error:
// cannot directly modify readonly tainted object (use a method or crossing function): b<VPBlock(1,1)>.Name
