// PKGPATH: gno.land/r/gnoprove/realms/c107drefstructv
// The zrealm_ref1 shape: a pointer to a struct-valued package variable
// carries the variable's field permissions.
package c107drefstructv

type S struct{ A int }

var s = S{A: 1}

// @ ensures s.A == 20
func Set(cur realm) {
	p := &s
	p.A = 20
}
