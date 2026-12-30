// PKGPATH: gno.land/r/demo/requiresinthestartvalueofavariable
package requiresinthestartvalueofavariable

var y = add(-5)

// @ requires x >= 0
// @ ensures result >= 0
func add(x int) int { return x }
