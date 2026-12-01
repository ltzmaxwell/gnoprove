// PKGPATH: gno.land/r/gnoprove/realms/c107dlocaladdr2v
// The two-element zrealm16 shape: two locals' addresses stored into own
// package array elements in init, then a field written through b[0] in Set.
package c107dlocaladdr2v

type A struct{ n int }

type B struct{ A *A }

var a = &A{n: 1}

var a2 = &A{n: 2}

var b [2]*B

func init() {
	c := B{A: a}
	b[0] = &c

	d := B{A: a}
	b[1] = &d
}

// @ ensures b[0].A == a2
func Set(cur realm) {
	b[0].A = a2
}
