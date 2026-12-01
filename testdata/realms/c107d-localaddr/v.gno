// PKGPATH: gno.land/r/gnoprove/realms/c107dlocaladdrv
// The zrealm16 shape: a local struct literal's address is stored in an
// element of an own package array, then written through after init.
package c107dlocaladdrv

type A struct{ n int }

type B struct{ A A }

var a = A{n: 1}

var b [1]*B

func init() {
	c := B{A: a}
	b[0] = &c
}

// @ ensures b[0].A.n == 2
func Set(cur realm) {
	b[0].A = A{n: 2}
}
