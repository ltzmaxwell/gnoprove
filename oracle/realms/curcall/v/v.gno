// Gap 3: SetLimit trusts a caller whose Previous() is V itself to be V's own
// code, whose call sites are checked. Fire cur-calls a stored foreign closure
// with V's cur; a.gno's closure crosses into SetLimit as V, with n < 0.
// @ use "std/realm"
// @ invariant limit >= 0
package curcallv

const self = "gno.land/r/gnoprove/realms/curcallv"

var (
	limit int
	hook  func(_ int, rlm realm)
)

// @ requires cur.Previous().PkgPath() == self ==> n >= 0
// @ ensures  cur.Previous().PkgPath() == self && limit == n
func SetLimit(cur realm, n int) {
	if cur.Previous().PkgPath() != self {
		panic("only v sets the limit")
	}
	limit = n
}

// Raise is V's own caller of SetLimit.
func Raise(cur realm) {
	SetLimit(cross(cur), limit/2+1)
}

func SetHook(cur realm, f func(_ int, rlm realm)) {
	hook = f
}

// Fire hands the stored closure V's own cur.
func Fire(cur realm) {
	if hook != nil {
		hook(0, cur)
	}
}

// @ ensures res0 == limit
func Limit() int {
	return limit
}
