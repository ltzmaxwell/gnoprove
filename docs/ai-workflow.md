# AI-Driven Gno Realm Verification Workflow

When an AI coding agent writes a Gno realm, unit tests only exercise the happy paths the agent thought of. `gnoprove` closes that gap with a tight, machine-checked loop:

1. **Write the realm** (clean production `.gno` with zero verification comments).
2. **Write the out-of-band specification** (`specs/*.spec.gno`) stating realm-wide invariants and per-function contracts.
3. **Verify under `-strict-ai -check-overflow -verify -vacuity -counterexample`** so the prover blocks cheating (`// @raw`, body `assume`, `-partial`), proves contracts are non-vacuous, and returns concrete Z3 counterexamples whenever a bug exists.
4. **Fix the realm from the counterexample** and re-verify until Silicon proves every function.
5. **Run on GnoVM (`gno test`)** and gate future PRs with the reusable GitHub Action (`uses: ltzmaxwell/gnoprove@main`).

---

## Worked Scenario: DAO Linear Grant Vesting Realm

A DAO funds a contributor grant (`totalGrant`) that vests linearly at `ratePerBlock` between `startHeight` and `endHeight`. The beneficiary calls `Claim` to withdraw unlocked funds, and the DAO can call `Revoke` to cancel the unvested remainder.

**Files in this walkthrough:**
- Initial AI draft (buggy): [`examples/ai-workflow/grant_vesting/draft_v1/vesting.gno`](../examples/ai-workflow/grant_vesting/draft_v1/vesting.gno)
- Verified production realm (zero inline `// @` comments): [`examples/ai-workflow/grant_vesting/vesting.gno`](../examples/ai-workflow/grant_vesting/vesting.gno)
- Out-of-band formal specification: [`examples/ai-workflow/grant_vesting/specs/vesting.spec.gno`](../examples/ai-workflow/grant_vesting/specs/vesting.spec.gno)
- GnoVM lifecycle test: [`examples/ai-workflow/grant_vesting/vesting_test.gno`](../examples/ai-workflow/grant_vesting/vesting_test.gno)

### Step 1: State the Realm Properties Out-of-Band (`specs/vesting.spec.gno`)

Keeping contracts in a separate `.spec.gno` file attached via `-spec` means production `.gno` files stay untouched and every diagnostic reports the exact original source line:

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

Running `gnoprove` with `-strict-ai`, `-check-overflow`, `-vacuity`, and `-counterexample` immediately rejects Draft v1:

```sh
gnoprove -strict-ai -check-overflow -verify -vacuity -counterexample \
  -spec examples/ai-workflow/grant_vesting/specs/vesting.spec.gno \
  examples/ai-workflow/grant_vesting/draft_v1/vesting.gno
```

**Observed Silicon output:**

```text
examples/ai-workflow/grant_vesting/draft_v1/vesting.gno:57: in Revoke: [0] Postcondition of Revoke might not hold. Assertion claimed <= totalGrant might not hold.
    generated: ensures globals().glob_claimed >= 0 && globals().glob_claimed <= globals().glob_totalGrant
  where: height = 0, vested = 0, refund = 6754, result = 6754, totalGrant = 0, old(totalGrant) = 6754, claimed = 6754, startHeight = 6754, endHeight = 6754, ratePerBlock = 6754, revoked = true, old(revoked) = false
no vacuity: all 7 bodies can be run to the end
```

Z3 synthesized a concrete exploit trace: the beneficiary has already claimed `6754`, `Revoke(height=0)` computes `vested = 0`, refunds the full `6754` back to the DAO, and leaves `claimed = 6754 > totalGrant = 0` — breaking realm solvency and double-spending the grant.

### Step 3: AI Fixes Draft v2 -> 100% Verified

Guided by the counterexample, the agent adds explicit domain caps in `InitGrant` (`MaxGrant = 1e9`, `MaxDuration = 1e9`, `MaxRate = 1e6`, guaranteeing `elapsed * ratePerBlock <= 1e15 < MaxInt64` so multiplication never overflows) and adds the solvency guard in `Revoke`:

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

**Observed Silicon output:**

```text
no vacuity: all 7 contracts are satisfiable
no vacuity: all 7 bodies can be run to the end
verified 5 functions
```

Every function (`InitGrant`, `VestedAt`, `Claim`, `Revoke`, `Remaining`) and all 5 realm invariants are proved overflow-free, non-vacuous, and `-strict-ai` compliant without adding a single comment to `vesting.gno`.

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

Drop this workflow into `.github/workflows/gnoprove.yml` so every AI-authored PR is gated on formal verification and uploads SARIF 2.1.0 findings directly to GitHub Code Scanning:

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

Without a soundness gate, an AI agent can make a verifier report "verified" by inserting `// @raw`, body `assume` statements, or `-partial`. Passing `-strict-ai` (included in `-audit`) rejects all escape hatches and pairs with `-vacuity` to ensure every contract is satisfiable and every function body is reachable.
