package grant_vesting

// Draft v1: initial AI-generated DAO grant vesting realm.
// Passes basic unit tests, but has hidden int64 overflows in VestedAt
// (elapsed * ratePerBlock) and a solvency bug in Revoke if called at an
// earlier height than already claimed.

var (
	totalGrant   int64
	claimed      int64
	startHeight  int64
	endHeight    int64
	ratePerBlock int64
	revoked      bool
)

func InitGrant(_ realm, amount, start, end, rate int64) {
	if amount <= 0 || end <= start || rate <= 0 {
		panic("invalid grant parameters")
	}
	if totalGrant != 0 {
		panic("already initialized")
	}
	totalGrant = amount
	claimed = 0
	startHeight = start
	endHeight = end
	ratePerBlock = rate
	revoked = false
}

func VestedAt(height int64) int64 {
	if totalGrant == 0 || height <= startHeight {
		return 0
	}
	if height >= endHeight {
		return totalGrant
	}
	elapsed := height - startHeight
	vested := elapsed * ratePerBlock
	if vested > totalGrant {
		return totalGrant
	}
	return vested
}

func Claim(_ realm, height int64) int64 {
	vested := VestedAt(height)
	if vested <= claimed {
		return 0
	}
	delta := vested - claimed
	claimed = claimed + delta
	return delta
}

func Revoke(_ realm, height int64) int64 {
	if revoked {
		panic("already revoked")
	}
	vested := VestedAt(height)
	refund := totalGrant - vested
	totalGrant = vested
	revoked = true
	return refund
}

func Remaining() int64 {
	return totalGrant - claimed
}
