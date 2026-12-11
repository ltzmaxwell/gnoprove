// Sidecar formal specification for gno.land/r/gnoswap/emission
// (unmodified mainnet GnoSwap GNS token emission & distribution realm).
//
// Proves core tokenomics, accounting, halt, and RBAC invariants across all 8 files:
//   - Realm-wide invariants (established by init() and preserved across every entrypoint,
//     including cross-realm calls and dynamic callback re-entrancy):
//     * Exact BPS conservation:
//       distributionBpsPct[LIQUIDITY_STAKER] + distributionBpsPct[DEVOPS] +
//       distributionBpsPct[COMMUNITY_POOL] + distributionBpsPct[GOV_STAKER] == 10000
//     * Valid target domain: keys of distributionBpsPct are exactly {1, 2, 3, 4},
//       each in [0, 10000]
//     * Schedule overflow-freedom:
//       0 <= distributionStartTimestamp <= MaxInt64 - 12_years
//     * Non-negative state: leftGNSAmount >= 0, lastExecutedTimestamp >= 0
//   - Privileged RBAC & halt guards:
//     * ChangeDistributionPct: !isHaltedEmission(), Admin||Governance, exact new BPS stored
//     * SetDistributionStartTime: !isHaltedEmission(), Admin||Governance, valid future start
//     * ClearDistributedToStaker: Staker role, resets distributedToStaker == 0
//     * ClearDistributedToGovStaker: GovStaker role, resets distributedToGovStaker == 0
//     * SetOnDistributionPctChangeCallback: Staker role
//     * SetDefaultInitialPoolChecker: Pool role, non-nil checker
//   - Halt safety & exact BPS math:
//     * MintAndDistributeGns: halted ==> returns (0, false) and leaves left/last
//       timestamps and every distributed/accumulated counter unchanged
//     * calculateAmount: exact (amount * bptPct) / 10000 with overflow/range guards
package emission

// @ use "gnoswap/rbac_role"
// @ use "gnoswap/access_client"
// @ use "gnoswap/halt_client"
// @ use "gnoswap/gnsmath_safe"
// @ use "gnoswap/gns_client"
// @ use "gnoswap/time_fmt"
// @ use "gnoswap/mdtable"
// @ use "gnoswap/ufmt"

// @ invariant distributionBpsPct != nil
// @ invariant has(distributionBpsPct, 1) && has(distributionBpsPct, 2) && has(distributionBpsPct, 3) && has(distributionBpsPct, 4)
// @ invariant 0 <= distributionBpsPct[1] && distributionBpsPct[1] <= 10000
// @ invariant 0 <= distributionBpsPct[2] && distributionBpsPct[2] <= 10000
// @ invariant 0 <= distributionBpsPct[3] && distributionBpsPct[3] <= 10000
// @ invariant 0 <= distributionBpsPct[4] && distributionBpsPct[4] <= 10000
// @ invariant distributionBpsPct[1] + distributionBpsPct[2] + distributionBpsPct[3] + distributionBpsPct[4] == 10000
// @ invariant leftGNSAmount >= 0
// @ invariant lastExecutedTimestamp >= 0
// @ invariant distributionStartTimestamp >= 0 && distributionStartTimestamp <= 9223372036854775807 - 378432000

// ---- assert.gno ----

// @ ensures old(defaultInitialPoolChecker) != nil
func assertDefaultInitialPoolExists()

// @ ensures (result == nil) == (target == 1 || target == 2 || target == 3 || target == 4)
func validateDistributionTarget(target int) error

// @ ensures target == 1 || target == 2 || target == 3 || target == 4
func assertValidDistributionTarget(target int)

// @ ensures 0 <= liquidityStakerPct && liquidityStakerPct <= 10000
// @ ensures 0 <= devOpsPct && devOpsPct <= 10000
// @ ensures 0 <= communityPoolPct && communityPoolPct <= 10000
// @ ensures 0 <= govStakerPct && govStakerPct <= 10000
// @ ensures liquidityStakerPct + devOpsPct + communityPoolPct + govStakerPct == 10000
func assertValidDistributionPct(liquidityStakerPct, devOpsPct, communityPoolPct, govStakerPct int64) {
	// @ invariant percentages != nil && readsAll(percentages, 1/2) && len(percentages) == 4
	// @ invariant percentages[0] == liquidityStakerPct && percentages[1] == devOpsPct && percentages[2] == communityPoolPct && percentages[3] == govStakerPct
	// @ invariant i >= 1 ==> 0 <= liquidityStakerPct && liquidityStakerPct <= 10000
	// @ invariant i >= 2 ==> 0 <= devOpsPct && devOpsPct <= 10000
	// @ invariant i >= 3 ==> 0 <= communityPoolPct && communityPoolPct <= 10000
	// @ invariant i >= 4 ==> 0 <= govStakerPct && govStakerPct <= 10000
	for {}
}

// ---- distribution.gno ----

// @ ensures !isHaltedEmission()
// @ ensures (accessHasRole("admin") && accessRoleAddr("admin") == cur.Previous().Address()) || (accessHasRole("governance") && accessRoleAddr("governance") == cur.Previous().Address())
// @ ensures 0 <= liquidityStakerPct && liquidityStakerPct <= 10000
// @ ensures 0 <= devOpsPct && devOpsPct <= 10000
// @ ensures 0 <= communityPoolPct && communityPoolPct <= 10000
// @ ensures 0 <= govStakerPct && govStakerPct <= 10000
// @ ensures liquidityStakerPct + devOpsPct + communityPoolPct + govStakerPct == 10000
// @ ensures distributionBpsPct[1] == liquidityStakerPct
// @ ensures distributionBpsPct[2] == devOpsPct
// @ ensures distributionBpsPct[3] == communityPoolPct
// @ ensures distributionBpsPct[4] == govStakerPct
func ChangeDistributionPct(cur realm, liquidityStakerPct int64, devOpsPct int64, communityPoolPct int64, govStakerPct int64)

// @ requires distributionBpsPct != nil
// @ requires 0 <= liquidityStakerPct && liquidityStakerPct <= 10000
// @ requires 0 <= devOpsPct && devOpsPct <= 10000
// @ requires 0 <= communityPoolPct && communityPoolPct <= 10000
// @ requires 0 <= govStakerPct && govStakerPct <= 10000
// @ requires liquidityStakerPct + devOpsPct + communityPoolPct + govStakerPct == 10000
// @ ensures  distributionBpsPct != nil
// @ ensures  has(distributionBpsPct, 1) && has(distributionBpsPct, 2) && has(distributionBpsPct, 3) && has(distributionBpsPct, 4)
// @ ensures  distributionBpsPct[1] == liquidityStakerPct
// @ ensures  distributionBpsPct[2] == devOpsPct
// @ ensures  distributionBpsPct[3] == communityPoolPct
// @ ensures  distributionBpsPct[4] == govStakerPct
func changeDistributionPcts(liquidityStakerPct, devOpsPct, communityPoolPct, govStakerPct int64)

// @ requires distributionBpsPct != nil
// @ ensures  res0 != nil && acc(res0) && res0 != distributionBpsPct
// @ ensures  distributionBpsPct == old(distributionBpsPct)
// @ ensures  has(distributionBpsPct, 1) == old(has(distributionBpsPct, 1)) && distributionBpsPct[1] == old(distributionBpsPct[1])
// @ ensures  has(distributionBpsPct, 2) == old(has(distributionBpsPct, 2)) && distributionBpsPct[2] == old(distributionBpsPct[2])
// @ ensures  has(distributionBpsPct, 3) == old(has(distributionBpsPct, 3)) && distributionBpsPct[3] == old(distributionBpsPct[3])
// @ ensures  has(distributionBpsPct, 4) == old(has(distributionBpsPct, 4)) && distributionBpsPct[4] == old(distributionBpsPct[4])
func calculateDistributableAmounts(amount int64) (map[int]int64, int64) {
	// @ invariant distributable != nil && acc(distributable) && distributable != distributionBpsPct
	// @ invariant distributionBpsPct == old(distributionBpsPct)
	// @ invariant has(distributionBpsPct, 1) == old(has(distributionBpsPct, 1)) && distributionBpsPct[1] == old(distributionBpsPct[1])
	// @ invariant has(distributionBpsPct, 2) == old(has(distributionBpsPct, 2)) && distributionBpsPct[2] == old(distributionBpsPct[2])
	// @ invariant has(distributionBpsPct, 3) == old(has(distributionBpsPct, 3)) && distributionBpsPct[3] == old(distributionBpsPct[3])
	// @ invariant has(distributionBpsPct, 4) == old(has(distributionBpsPct, 4)) && distributionBpsPct[4] == old(distributionBpsPct[4])
	for {}
}

// @ ensures 0 <= amount && amount <= 9223372036854775807 / 10000
// @ ensures 0 <= bptPct && bptPct <= 10000
// @ ensures result == (amount * bptPct) / 10000
// @ ensures 0 <= result && result <= amount
func calculateAmount(amount, bptPct int64) int64

// @ requires targets != nil && acc(targets)
// @ ensures  acc(targets)
// @ ensures  res1 == nil ==> res0 != nil && acc(res0)
func applyDistribution(targets map[int]int64) (map[address]int64, error) {
	// @ invariant targets != nil && acc(targets)
	// @ invariant amountByAddress != nil && acc(amountByAddress)
	for {}
}

// @ requires targets != nil && acc(targets, 1/2)
// @ ensures  acc(targets, 1/2) && result == nil
func transferToTarget(_ int, rlm realm, targets map[address]int64) error {
	// @ invariant targets != nil && acc(targets, 1/2)
	for {}
}

// @ ensures (res1 == nil) == (target == 1 || target == 2 || target == 3 || target == 4)
// @ ensures res1 == nil ==> 0 <= res0 && res0 <= 10000 && res0 == distributionBpsPct[target]
// @ ensures res1 != nil ==> res0 == 0
func GetDistributionBpsPct(target int) (int64, error)

// @ ensures result == distributedToStaker
func GetDistributedToStaker() int64

// @ ensures result == distributedToDevOps
func GetDistributedToDevOps() int64

// @ ensures result == distributedToCommunityPool
func GetDistributedToCommunityPool() int64

// @ ensures result == distributedToGovStaker
func GetDistributedToGovStaker() int64

// @ ensures toStaker == distributedToStaker
// @ ensures toDevOps == distributedToDevOps
// @ ensures toCommunityPool == distributedToCommunityPool
// @ ensures toGovStaker == distributedToGovStaker
func AccumulateDistributedInfo() (toStaker, toDevOps, toCommunityPool, toGovStaker int64)

// @ ensures result == accuDistributedToStaker
func GetAccuDistributedToStaker() int64

// @ ensures result == accuDistributedToDevOps
func GetAccuDistributedToDevOps() int64

// @ ensures result == accuDistributedToCommunityPool
func GetAccuDistributedToCommunityPool() int64

// @ ensures result == accuDistributedToGovStaker
func GetAccuDistributedToGovStaker() int64

// @ ensures 0 <= distributionPct && distributionPct <= 10000
// @ ensures result >= 0
func GetEmissionAmountPerSecondBy(timestamp, distributionPct int64) int64

// @ ensures res1 == nil && res0 >= 0
func GetStakerEmissionAmountPerSecond() (int64, error)

// @ ensures res2 == nil ==> res0 != nil && res1 != nil
func GetStakerEmissionAmountPerSecondInRange(start, end int64) ([]int64, []int64, error) {
	// @ invariant gnsHalvingBlocks != nil && gnsHalvingEmissions != nil
	// @ invariant readsAll(gnsHalvingBlocks, 1/2) && readsAll(gnsHalvingEmissions, 1/2)
	// @ invariant halvingBlocks != nil && halvingEmissions != nil
	// @ invariant accAll(halvingBlocks) && accAll(halvingEmissions)
	// @ invariant len(halvingBlocks) == len(gnsHalvingBlocks) && len(halvingEmissions) == len(gnsHalvingEmissions) && len(gnsHalvingBlocks) == len(gnsHalvingEmissions)
	for {}
}

// @ ensures accessHasRole("staker") && accessRoleAddr("staker") == cur.Previous().Address()
// @ ensures distributedToStaker == 0
func ClearDistributedToStaker(cur realm)

// @ ensures accessHasRole("gov_staker") && accessRoleAddr("gov_staker") == cur.Previous().Address()
// @ ensures distributedToGovStaker == 0
func ClearDistributedToGovStaker(cur realm)

// @ requires distributionBpsPct != nil
// @ requires target == 1 || target == 2 || target == 3 || target == 4
// @ requires 0 <= pct && pct <= 10000
// @ ensures  distributionBpsPct != nil && has(distributionBpsPct, target) && distributionBpsPct[target] == pct
// @ ensures  forall k int :: {has(distributionBpsPct, k)} k != target ==> has(distributionBpsPct, k) == old(has(distributionBpsPct, k)) && (has(distributionBpsPct, k) ==> distributionBpsPct[k] == old(distributionBpsPct[k]))
func setDistributionBpsPct(target int, pct int64)

// @ ensures target == 1 ==> result == "LIQUIDITY_STAKER"
// @ ensures target == 2 ==> result == "DEVOPS"
// @ ensures target == 3 ==> result == "COMMUNITY_POOL"
// @ ensures target == 4 ==> result == "GOV_STAKER"
// @ ensures (target != 1 && target != 2 && target != 3 && target != 4) ==> result == "UNKNOWN"
func targetToStr(target int) string

// ---- emission.gno ----

// @ ensures amount >= 0 && leftGNSAmount == amount
func setLeftGNSAmount(amount int64)

// @ ensures timestamp >= 0 && lastExecutedTimestamp == timestamp
func setLastExecutedTimestamp(timestamp int64)

// @ ensures isHaltedEmission() ==> res0 == 0 && !res1
// @ ensures isHaltedEmission() ==> leftGNSAmount == old(leftGNSAmount) && lastExecutedTimestamp == old(lastExecutedTimestamp)
// @ ensures isHaltedEmission() ==> distributedToStaker == old(distributedToStaker) && distributedToDevOps == old(distributedToDevOps) && distributedToCommunityPool == old(distributedToCommunityPool) && distributedToGovStaker == old(distributedToGovStaker)
// @ ensures isHaltedEmission() ==> accuDistributedToStaker == old(accuDistributedToStaker) && accuDistributedToDevOps == old(accuDistributedToDevOps) && accuDistributedToCommunityPool == old(accuDistributedToCommunityPool) && accuDistributedToGovStaker == old(accuDistributedToGovStaker)
// @ ensures !isHaltedEmission() ==> res1
func MintAndDistributeGns(cur realm) (int64, bool)

// @ ensures !isHaltedEmission()
// @ ensures (accessHasRole("admin") && accessRoleAddr("admin") == cur.Previous().Address()) || (accessHasRole("governance") && accessRoleAddr("governance") == cur.Previous().Address())
// @ ensures startTimestamp > 0 && startTimestamp <= 9223372036854775807 - 378432000
// @ ensures distributionStartTimestamp == startTimestamp
func SetDistributionStartTime(cur realm, startTimestamp int64)

// @ ensures accessHasRole("staker") && accessRoleAddr("staker") == cur.Previous().Address()
// @ ensures callback == nil ==> onDistributionPctChangeCallback == nil
func SetOnDistributionPctChangeCallback(cur realm, callback func(cur realm, emissionAmountPerSecond int64))

// @ ensures accessHasRole("pool") && accessRoleAddr("pool") == cur.Previous().Address()
// @ ensures checker != nil && defaultInitialPoolChecker == checker
func SetDefaultInitialPoolChecker(cur realm, checker func(poolPath string) bool)

// ---- errors.gno ----

// @ ensures result != nil
func makeErrorWithDetails(message string, detail string) error

// ---- getter.gno ----

// @ ensures result == leftGNSAmount && result >= 0
func GetLeftGNSAmount() int64

// @ ensures result == distributionStartTimestamp && result >= 0
func GetDistributionStartTimestamp() int64

// @ ensures result == lastExecutedTimestamp && result >= 0
func GetLastExecutedTimestamp() int64

// @ ensures result != nil && acc(result)
func GetAllDistributionBpsPct() map[int]int64 {
	// @ invariant result != nil && acc(result)
	for {}
}

// @ ensures result == accuDistributedToStaker + accuDistributedToDevOps + accuDistributedToCommunityPool + accuDistributedToGovStaker
func GetTotalAccuDistributed() int64

// @ ensures result == distributedToStaker + distributedToDevOps + distributedToCommunityPool + distributedToGovStaker
func GetTotalDistributed() int64

// @ ensures distributionStartTimestamp == old(distributionStartTimestamp)
// @ ensures distributionStartTimestamp == 0 ==> result == 0
// @ ensures distributionStartTimestamp > 0 ==> result == distributionStartTimestamp + 378432000 - 1
func GetDistributionEndTimestamp() int64

// @ ensures res0 != nil && acc(res0)
// @ ensures (distributionStartTimestamp == 0 || timestamp < distributionStartTimestamp) ==> res1 == amount && len(res0) == 0
// @ ensures (distributionStartTimestamp > 0 && timestamp > distributionStartTimestamp + 378432000 - 1) ==> res1 == amount && len(res0) == 0
func GetDistributableAmount(amount, timestamp int64) (map[int]int64, int64)

// ---- render.gno ----

// @ ensures path != "" ==> result == "404\n"
// @ ensures len(result) >= 0
func Render(path string) string

// @ ensures timestamp == 0 ==> result == zeroLabel
// @ ensures len(result) >= 0
func formatEmissionTimestamp(timestamp int64, zeroLabel string) string

// @ ensures len(result) >= 0
func formatGnsAmount(amount int64) string

// @ ensures len(result) >= 0
func formatDistributionPercent(bps int64) string

// @ ensures len(result) >= 0
func zeroPadUnsigned(value uint64, width int) string
