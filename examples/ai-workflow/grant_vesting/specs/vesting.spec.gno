package grant_vesting

// Out-of-band formal specification attached via:
//   gnoprove -strict-ai -check-overflow -verify -vacuity -spec vesting.spec.gno vesting.gno

// Realm-wide solvency and schedule invariants (hold between every transaction):
// @ invariant totalGrant >= 0 && totalGrant <= 1000000000
// @ invariant claimed >= 0 && claimed <= totalGrant
// @ invariant startHeight >= 0 && endHeight >= startHeight
// @ invariant endHeight - startHeight <= 1000000000
// @ invariant ratePerBlock >= 0 && ratePerBlock <= 1000000

// @ requires amount > 0 && amount <= 1000000000
// @ requires start >= 0 && end > start && end - start <= 1000000000
// @ requires rate > 0 && rate <= 1000000
// @ requires totalGrant == 0
// @ ensures  totalGrant == amount && claimed == 0 && !revoked
func InitGrant(_ realm, amount, start, end, rate int64)

// @ ensures result >= 0 && result <= totalGrant
func VestedAt(height int64) int64

// @ ensures result >= 0
// @ ensures claimed == old(claimed) + result
// @ ensures claimed <= totalGrant
func Claim(_ realm, height int64) int64

// @ requires !revoked
// @ ensures  revoked
// @ ensures  result >= 0 && result <= old(totalGrant)
// @ ensures  totalGrant + result == old(totalGrant)
// @ ensures  claimed <= totalGrant
func Revoke(_ realm, height int64) int64

// @ ensures result >= 0 && result == totalGrant - claimed
func Remaining() int64
