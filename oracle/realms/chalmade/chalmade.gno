// Package chalmade shows on the VM that outside code gives a realm no struct of
// the realm's own type but the ones it got from there, their copies and zero
// ones: it can set no field. So such an argument holds what our code stored.
// Not so when every field is exported: a pointer conversion then makes one.
package chalmade
