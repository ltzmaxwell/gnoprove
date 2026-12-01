// The spoofer: its closure, cur-called by V.Fire, gets V's cur and crosses
// into SetLimit with Previous() == V. Not proved; oracle/realms/curcall runs it.
package curcalla

import v "gno.land/r/gnoprove/realms/curcallv"

func Arm(cur realm) {
	v.SetHook(cross(cur), func(_ int, rlm realm) {
		v.SetLimit(cross(rlm), -1)
	})
}
