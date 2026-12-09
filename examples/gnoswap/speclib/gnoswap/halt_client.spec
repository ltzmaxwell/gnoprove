// Abstract client contract for gno.land/r/gnoswap/halt/v1 guards.
// Models the external halt realm's read-only guard assertions.

pure func isHaltedXGns() bool
pure func isHaltedWithdraw() bool
pure func isHaltedEmission() bool

assume func halt.AssertIsNotHaltedXGns()
  ensures !isHaltedXGns()

assume func halt.AssertIsNotHaltedWithdraw()
  ensures !isHaltedWithdraw()

assume func halt.AssertIsNotHaltedEmission()
  ensures !isHaltedEmission()

assume pure func halt.IsHaltedEmission() bool
  ensures result == isHaltedEmission()
