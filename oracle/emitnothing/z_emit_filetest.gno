// PKGPATH: gno.land/r/gnoprove/oracle/emitnothing/runemit
package runemit

import "chain"

var pkgVar = 7

type box struct{ field int }

var held = &box{field: 11}

func main() {
	held.field = 11
	fresh := &box{field: 3}
	chain.Emit("e", "k", "v")
	if pkgVar != 7 || held.field != 11 || fresh.field != 3 {
		panic("chain.Emit changed the state")
	}
	println("chain.Emit changed nothing")
}

// Output:
// chain.Emit changed nothing
