package grant_vesting

// Draft v2 (verified): DAO grant vesting realm with explicit domain caps
// (MaxGrant, MaxDuration, MaxRate) ensuring elapsed * ratePerBlock <= 1e15 < MaxInt64,
// and a solvency guard in Revoke ensuring totalGrant never drops below claimed.
// Zero // @ annotations in production code; all contracts live in vesting.spec.gno.

const (
	MaxGrant    int64 = 1000000000 // 1e9 ugnot
	MaxDuration int64 = 1000000000 // 1e9 blocks
	MaxRate     int64 = 1000000    // 1e6 ugnot/block
)

var (
	totalGrant   int64
	claimed      int64
	startHeight  int64
	endHeight    int64
	ratePerBlock int64
	revoked      bool
)

func InitGrant(_ realm, amount, start, end, rate int64) {
	if amount <= 0 || amount > MaxGrant {
		panic("invalid grant amount")
	}
	if start < 0 || end <= start || end-start > MaxDuration {
		panic("invalid vesting schedule")
	}
	if rate <= 0 || rate > MaxRate {
		panic("invalid vesting rate")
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
	if vested < claimed {
		panic("vested below claimed")
	}
	refund := totalGrant - vested
	totalGrant = vested
	revoked = true
	return refund
}

func Remaining() int64 {
	return totalGrant - claimed
}
