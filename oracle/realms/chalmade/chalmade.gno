// Package chalmade shows on the VM that outside code gives a realm no struct of
// the realm's own type but the ones it got from there, their copies and zero
// ones: it can set no field. So such an argument holds what our code stored.
// The gno at 7c0d7e34 let a pointer conversion make one when every field is
// exported; v1.10.0 stops it, and gnoprove still counts on nothing there.
package chalmade
