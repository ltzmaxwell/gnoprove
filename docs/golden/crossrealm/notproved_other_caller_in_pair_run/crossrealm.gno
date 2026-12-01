// This directory is NOT a broken twin: the tool ACCEPTS it in the two-realm
// run because of a known defect (it assumes the only caller is the realm in
// the same directory); it is here to show what that run does not cover.
// PKGPATH: gno.land/r/gnoprove/golden/crossrealm

// Realm A: the counter whose invariant is the claim, and the box it hands
// out. Cut from testdata/realms/handout and zrealm_crossrealm0 to the
// functions the claims need; the contracts are this page's.
// @ invariant total >= 0
package crossrealm

var total int

// Book is A's exported type: a value of it belongs to A's realm.
type Book struct {
	Note int
}

// book is A's own object. Box hands it out: realm gap 1.
var book = &Book{Note: 1}

// Deposit adds n. Anyone may call it with any argument, so the bound is
// checked in the code, not required of the caller.
// @ nopanic if n >= 0 && n <= 9223372036854775807 - total
// @ ensures total == old(total) + n
// @ ensures total >= 0
func Deposit(cur realm, n int) {
	if n < 0 {
		panic("negative deposit")
	}
	if n > 9223372036854775807-total {
		panic("deposit overflows")
	}
	// The mistake: it trusts that the caller is realm B.
	if cur.Previous().PkgPath() != "gno.land/r/gnoprove/golden/crossrealmb" {
		total = -1
		return
	}
	total += n
}

// Count has no panic path: it returns for every caller.
// @ nopanic
// @ ensures res0 == total && res0 >= 0
func Count() int {
	return total
}

// Box has no panic path: it returns for every caller.
// @ nopanic
// @ ensures res0 == book
func Box() *Book {
	return book
}
