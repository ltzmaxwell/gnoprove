// PKGPATH: gno.land/r/demo/account
package account

import "gno.land/p/demo/limits"

type Account struct{ *limits.Limits }

// @ requires l != nil && owns(l.Day)
func Set(cur realm, l *limits.Limits) {
	a := &Account{l}
	a.Day.From = 7
}
