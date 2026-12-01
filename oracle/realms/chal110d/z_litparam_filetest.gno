// PKGPATH: gno.land/r/gnoprove/realms/chal110drun/runlitparam
package runlitparam

import (
	"gno.land/p/gnoland/boards/v0"

	v "gno.land/r/gnoprove/realms/c110dlitparam"
)

var mine = &boards.Board{Name: "mine"}

// c110d-litparam: the handed-out literal stores its parameter; get's inferred owned(result) misses it.
func main(cur realm) {
	v.Setter()(mine)
	v.Write(cross(cur))
	println("write ran: Name", mine.Name)
}

// Error:
// cannot directly modify readonly tainted object (use a method or crossing function): b<VPBlock(1,1)>.Name
