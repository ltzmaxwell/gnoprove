// PKGPATH: gno.land/r/sys/validators/v0
// Verified validator-set lookup & voting-power summation helpers extracted from
// gno.land/r/sys/validators/v0/validators.gno (GNO_COMMIT 7c0d7e340).
package validators

import "gno.land/p/sys/validators/v0"

const maxInt64 = 9223372036854775807

// IsValidator returns true if addr is present in set.
//@ preserves ownsAll(set)
func IsValidator(set []validators.Validator, addr address) bool {
	for _, v := range set {
		if v.Address == addr {
			return true
		}
	}
	return false
}

// GetValidator returns the validator with the given address from set;
// panics if absent.
//@ preserves ownsAll(set)
//@ ensures   result.Address == addr
func GetValidator(set []validators.Validator, addr address) validators.Validator {
	for _, v := range set {
		if v.Address == addr {
			return v
		}
	}
	panic("validator not found")
}

// TotalVotingPower sums non-negative validator voting powers without 64-bit overflow.
//@ preserves ownsAll(set)
//@ ensures   result >= 0
func TotalVotingPower(set []validators.Validator) int64 {
	var total int64 = 0
	//@ invariant ownsAll(set) && len(set) == old(len(set)) && len(set) <= cap(set)
	//@ invariant total >= 0 && total <= maxInt64
	for _, v := range set {
		if v.VotingPower < 0 {
			panic("negative voting power")
		}
		if v.VotingPower > maxInt64-total {
			panic("voting power overflow")
		}
		total += v.VotingPower
	}
	return total
}
