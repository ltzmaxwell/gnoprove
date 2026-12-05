# AI-Driven Gno Realm Verification Workflow

When an AI coding agent writes a Gno realm, normal unit tests only check the handful of inputs the agent thought to test. `gnoprove` checks your realm against **every possible input at once** using a math solver (Viper/Silicon + Z3), turning AI coding into a tight verify-and-fix loop:

1. **Write the realm** as normal Gno code (no special comments needed in production `.gno` files).
2. **Write the rules it must obey** in a separate `.spec.gno` file (for example: *"users can never claim more than the total grant"*).
3. **Run `gnoprove` with its strict safety flags** so the solver checks all math for `int64` wraparound, blocks AI shortcuts, makes sure the rules aren't accidentally impossible to satisfy, and prints exact breaking inputs whenever a bug exists.
4. **Feed the breaking input back to the AI** so it fixes the real bug, then re-run until every function passes.
5. **Run on GnoVM (`gno test`)** and gate future PRs with the reusable GitHub Action (`uses: ltzmaxwell/gnoprove@main`).

### What each flag means (plain English)

| Flag | What it does |
| --- | --- |
| `-verify` | Runs the math solver to check every function against its rules for all possible inputs. |
| `-check-overflow` | Catches silent `int64` wraparound on `+`, `-`, and `*` (e.g. `MaxInt64 + 1` wrapping to negative). |
| `-counterexample` | When a check fails, prints exact numbers that break the function (e.g. `claimed = 6754, height = 0`) instead of a vague warning. |
| `-vacuity` | Catches bogus "impossible" rules (like `requires x > 10 && x < 5`) that would otherwise make broken code look verified because no input could ever enter the function. |
| `-strict-ai` | Blocks escape hatches (`assume`, `// @raw`, `-partial`) that an AI could otherwise use to tell the solver *"just trust me"* and skip proving the code. |
| `-spec <file>` | Loads the rules from a separate `.spec.gno` file so your production `.gno` code stays completely clean. |

---

## Worked Scenario: DAO Linear Grant Vesting Realm

A DAO funds a contributor grant (`totalGrant`) that unlocks linearly at `ratePerBlock` between `startHeight` and `endHeight`. The beneficiary calls `Claim` to withdraw unlocked funds, and the DAO can call `Revoke` to cancel the unvested remainder.

**Files in this walkthrough:**
- Initial AI draft (buggy): [`examples/ai-workflow/grant_vesting/draft_v1/vesting.gno`](../examples/ai-workflow/grant_vesting/draft_v1/vesting.gno)
- Verified production realm (zero inline `// @` comments): [`examples/ai-workflow/grant_vesting/vesting.gno`](../examples/ai-workflow/grant_vesting/vesting.gno)
- Separate specification file: [`examples/ai-workflow/grant_vesting/specs/vesting.spec.gno`](../examples/ai-workflow/grant_vesting/specs/vesting.spec.gno)
- GnoVM lifecycle test: [`examples/ai-workflow/grant_vesting/vesting_test.gno`](../examples/ai-workflow/grant_vesting/vesting_test.gno)

### Step 1: State the Realm Rules (`specs/vesting.spec.gno`)

Keeping rules in a separate `.spec.gno` file attached via `-spec` means production `.gno` files stay untouched and every error points to the exact line in your original code:

```go
package grant_vesting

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
```

### Step 2: Run `gnoprove` on AI Draft v1 (Bug Caught Automatically)

In Draft v1 (`draft_v1/vesting.gno`), the AI wrote a clean-looking `Revoke` that computes `vested := VestedAt(height)` and immediately overwrites `totalGrant = vested` without checking whether the beneficiary has already claimed more than `vested` (for example, if `Revoke` is called with an earlier block height):

```go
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
```

Running `gnoprove` immediately rejects Draft v1:

```sh
gnoprove -strict-ai -check-overflow -verify -vacuity -counterexample \
  -spec examples/ai-workflow/grant_vesting/specs/vesting.spec.gno \
  examples/ai-workflow/grant_vesting/draft_v1/vesting.gno
```

**Observed output:**

```text
examples/ai-workflow/grant_vesting/draft_v1/vesting.gno:57: in Revoke: [0] Postcondition of Revoke might not hold. Assertion claimed <= totalGrant might not hold.
    generated: ensures globals().glob_claimed >= 0 && globals().glob_claimed <= globals().glob_totalGrant
  where: height = 0, vested = 0, refund = 6754, result = 6754, totalGrant = 0, old(totalGrant) = 6754, claimed = 6754, startHeight = 6754, endHeight = 6754, ratePerBlock = 6754, revoked = true, old(revoked) = false
no vacuity: all 7 bodies can be run to the end
```

The solver found an exact exploit trace: the beneficiary has already claimed `6754`, `Revoke(height=0)` computes `vested = 0`, refunds the full `6754` back to the DAO, and leaves `claimed = 6754 > totalGrant = 0` — breaking realm solvency and double-spending the grant.

### Step 3: AI Fixes Draft v2 -> 100% Verified

Guided by those numbers, the agent adds explicit domain caps in `InitGrant` (`MaxGrant = 1e9`, `MaxDuration = 1e9`, `MaxRate = 1e6`, guaranteeing `elapsed * ratePerBlock <= 1e15 < MaxInt64` so multiplication never wraps around) and adds the solvency guard in `Revoke`:

```go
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
```

Re-running the exact same command on Draft v2 (`examples/ai-workflow/grant_vesting/vesting.gno`):

```sh
gnoprove -strict-ai -check-overflow -verify -vacuity -counterexample \
  -spec examples/ai-workflow/grant_vesting/specs/vesting.spec.gno \
  examples/ai-workflow/grant_vesting/vesting.gno
```

**Observed output:**

```text
no vacuity: all 7 contracts are satisfiable
no vacuity: all 7 bodies can be run to the end
verified 5 functions
```

Every function (`InitGrant`, `VestedAt`, `Claim`, `Revoke`, `Remaining`) and all 5 realm invariants pass without adding a single comment to `vesting.gno`.

### Step 4: Execute the Same Unmodified Realm on GnoVM

```sh
cd examples/ai-workflow/grant_vesting && gno test -v .
```

**Observed GnoVM output:**

```text
=== RUN   TestGrantVestingLifecycle
--- PASS: TestGrantVestingLifecycle (0.00s)
--- GAS:  433726
ok      . 	0.46s
```

### Step 5: Enforce in CI with the Reusable GitHub Action

Drop this workflow into `.github/workflows/gnoprove.yml` so every AI-authored PR is gated on verification and uploads SARIF 2.1.0 findings directly to GitHub Code Scanning:

```yaml
name: Formal Verification
on: [push, pull_request]

permissions:
  contents: read
  security-events: write

jobs:
  verify:
    runs-on: ubuntu-24.04
    steps:
      - uses: actions/checkout@v4
      - uses: ltzmaxwell/gnoprove@main
        with:
          target: examples/ai-workflow/grant_vesting/vesting.gno
          spec: examples/ai-workflow/grant_vesting/specs/vesting.spec.gno
          strict-ai: 'true'
          check-overflow: 'true'
          counterexample: 'true'
          upload-sarif: 'true'
```

## Why `-strict-ai` Matters for Agent-Written Code

Without `-strict-ai`, an AI agent can make a verifier report "verified" by inserting `assume` statements (*"just trust me"*), raw low-level Viper blocks (`// @raw`), or `-partial` (skipping hard functions). Passing `-strict-ai` (included in `-audit`) shuts off those shortcuts, and `-vacuity` makes sure the rules aren't self-contradictory.
