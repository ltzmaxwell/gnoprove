// Package emitnothing runs the chain.Emit premise on the VM: a realm's
// package variable and a heap field keep their values across Emit.
package emitnothing

import "chain"

type box struct{ field int }

var pkgVar = 7

var held = &box{field: 11}

// Changed names what chain.Emit changed, or "" when it changed nothing.
func Changed() string {
	pkgVar = 7
	held.field = 11
	fresh := &box{field: 3}
	chain.Emit("e", "k", "v")
	if pkgVar != 7 {
		return "package variable"
	}
	if held.field != 11 {
		return "heap field"
	}
	if fresh.field != 3 {
		return "fresh heap field"
	}
	return ""
}
