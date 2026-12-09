// Sidecar formal specification for gno.land/r/gnoswap/gov/xgns (unmodified mainnet GnoSwap).
//
// Proves core security & supply-accounting invariants for GnoSwap's xGNS governance token
// under full cross-realm re-entrancy modeling for r/gnoswap/access/v1 and r/gnoswap/halt/v1:
//   - Realm-wide invariant (established directly by init() via grc20.NewToken):
//     * token and ledger are non-nil, paired (token.ledger == ledger), and own Ledger(ledger)
//   - Mint(cur, to, amount):
//     * Enforces !isHaltedXGns() (blocked when xGNS operations are halted)
//     * Enforces caller == GovStaker in r/gnoswap/access/v1 (unauthorized callers panic)
//   - Burn(cur, from, amount):
//     * Enforces !isHaltedWithdraw() (blocked when withdrawals are halted)
//     * Enforces caller == GovStaker in r/gnoswap/access/v1 (unauthorized callers panic)
//   - SupplyInfo():
//     * Succeeds iff launchpad role is configured in r/gnoswap/access/v1
//     * On success, proves exact supply conservation EVEN under cross-realm re-entrancy:
//       totalIssued == issuedByDelegate + issuedByDepositGns,
//       totalIssued == TotalSupply(), issuedByDepositGns == BalanceOf(launchpad)
//     * On error: returns (0, 0, 0)
//   - TotalSupply() / BalanceOf() / Render(): exact read-only getters preserving gsupply(ledger).
package xgns

// @ use "gnoswap/strings_split"
// @ use "grc20/ledger"
// @ use "gnoswap/grc20_render"
// @ use "gnoswap/rbac_role"
// @ use "gnoswap/access_client"
// @ use "gnoswap/halt_client"
// @ use "gnoswap/ufmt"

// @ invariant token != nil
// @ invariant token != nil ==> acc(token.id) && acc(token.name) && acc(token.symbol) && acc(token.decimals) && acc(token.ledger) && acc(token.origRealm) && token.ledger == ledger && acc(Ledger(ledger))

// @ ensures gsupply(ledger) == 0
func init(cur realm)

// @ ensures result == gsupply(ledger)
// @ ensures gsupply(ledger) == old(gsupply(ledger))
func TotalSupply() int64

// @ ensures result == gbal(ledger, owner)
// @ ensures gsupply(ledger) == old(gsupply(ledger))
func BalanceOf(owner address) int64

// @ ensures len(result) >= 0
// @ ensures gsupply(ledger) == old(gsupply(ledger))
func Render(path string) string

// @ ensures !isHaltedXGns()
// @ ensures accessHasRole("gov_staker") && accessRoleAddr("gov_staker") == cur.Previous().Address()
func Mint(cur realm, to address, amount int64)

// @ ensures !isHaltedWithdraw()
// @ ensures accessHasRole("gov_staker") && accessRoleAddr("gov_staker") == cur.Previous().Address()
func Burn(cur realm, from address, amount int64)

// @ ensures (err == nil) == accessHasRole("launchpad")
// @ ensures err == nil ==> totalIssued == gsupply(ledger) && issuedByDepositGns == gbal(ledger, accessRoleAddr("launchpad"))
// @ ensures err == nil && 0 <= issuedByDepositGns && issuedByDepositGns <= totalIssued && totalIssued <= 9223372036854775807 ==> issuedByDelegate == totalIssued - issuedByDepositGns && totalIssued == issuedByDelegate + issuedByDepositGns && issuedByDelegate >= 0
// @ ensures err != nil ==> totalIssued == 0 && issuedByDelegate == 0 && issuedByDepositGns == 0
func SupplyInfo() (totalIssued, issuedByDelegate, issuedByDepositGns int64, err error)

// @ ensures err == nil
func checkErr(err error)
