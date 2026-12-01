// PKGPATH: gno.land/r/gnoprove/realms/c120fnvaluev
// A package function value taking two value structs built from package
// variables: the call arguments are hoisted with their value types, never
// as Ref (T120).
package c120fnvaluev

type A struct{ n int }
type B struct{ m int }

var gA A
var gB B
var fn func(A, B, realm) float64

func Main(cur realm) float64 {
	return fn(A{gA.n}, B{gB.m}, cur)
}
