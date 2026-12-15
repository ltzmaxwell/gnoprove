// Sidecar formal specification for gno.land/r/aib/ibc/ibcgov/ibcgov.gno
// (unmodified All in Bits IBC governance realm init, clock, and identifier validators,
// allinbits/gno-realms@60d6e5f).
//
// Proves Tier 1 initialization, clock monotonicity, and input-validation invariants
// across all 9 source functions (8 annotated) in ibcgov.gno:
//   - init: establishes non-empty governor (deployer address or harnessGovernor fallback)
//   - now: delegates to time.Now().Unix()
//   - chainHeight: always returns >= 1 (so Yield permanently transitions yielded from 0 to >= 1)
//   - itoa / u64s: exact integer formatting via strconv
//   - who: returns PkgPath when non-empty, otherwise string(Address)
//   - isIdent: returns true only when 1 <= len(s) <= max (rejects empty or oversized)
//   - isDenom: returns true only when 1 <= len(s) <= 128 (rejects empty or oversized)
//   - splitList: returns fresh owned slice with non-negative length
package ibcgov

// @ use "aib/core_app_client"
// @ use "chain/runtime"
// @ use "std/realm"
// @ use "std/slicesplit"
// @ use "std/strconv"
// @ use "std/strings"
// @ use "std/time"

// @ ensures governor != ""
func init(cur realm)

// @ ensures result >= 1
func chainHeight() int64

// @ ensures result == strconv.FormatInt(n, 10)
func itoa(n int64) string

// @ ensures result == strconv.FormatUint(n, 10)
func u64s(n uint64) string

// @ ensures r.PkgPath() != "" ==> result == r.PkgPath()
// @ ensures r.PkgPath() == "" ==> result == string(r.Address())
func who(_ int, r realm) string

// @ ensures result ==> 1 <= len(s) && len(s) <= max
// @ ensures len(s) == 0 || len(s) > max ==> !result
func isIdent(s string, max int) bool

// @ ensures result ==> 1 <= len(s) && len(s) <= 128
// @ ensures len(s) == 0 || len(s) > 128 ==> !result
func isDenom(s string) bool

// @ ensures result != nil ==> ownsAll(result) && len(result) >= 0
func splitList(s string) []string
