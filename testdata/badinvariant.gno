// A realm invariant is owed by every exported entry point, and this
// file is the half that must FAIL. The other half -- a withdraw that
// checks, and so keeps it -- is in testdata/globals.gno.
// @ invariant balance >= 0
package badinvariant

var balance int

// Exported, so it owes the invariant on the way out. It does not
// check, so it must not verify.
func Withdraw(amount int) { balance = balance - amount }
