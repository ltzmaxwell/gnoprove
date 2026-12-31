// PKGPATH: gno.land/r/demo/requiresofafunctionkeptinavariable
package requiresofafunctionkeptinavariable

// @ invariant total >= 0
var total int

// @ ensures result >= 0
func Total() int { return total }

// @ requires x >= 0
func add(x int) { total = x }

func F() { f := add; f(-5) }
