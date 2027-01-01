# Verified Gno Realm Templates & AI Security Benchmark

Five standalone, formally verified Gno realm templates — each paired with a realistic security-bug mutant — verified end-to-end under `gnoprove -audit` (`-verify -vacuity -strict-ai -auto-fold -counterexample`).

## Usage

```sh
# Audit a realm (verify + vacuity + strict-ai + auto-fold + counterexample):
gnoprove -audit examples/verified/vault/vault.gno

# Machine-readable JSON + runnable counterexample test on failure:
gnoprove -audit -output-json -repro examples/verified/vault/broken_overflow.gno

# SARIF 2.1.0 for GitHub Code Scanning / CI (see docs/ci-audit.yml):
gnoprove -audit -sarif examples/verified/vault/vault.gno > gnoprove.sarif
```

## Benchmark Summary (Live Silicon + Z3)

| Realm | Functions | Spec / Code | Good Verdict | Broken Mutant | Security Bug Caught | Repro Generated |
|---|---:|---:|---|---|---|---|
| [vault](vault/vault.gno) | 4 | 9 / 27 (0.33x) | `verified` | [broken_overflow.gno](vault/broken_overflow.gno) | 64-bit signed deposit overflow (`amount = 9223372036854774665`) | Yes |
| [escrow](escrow/escrow.gno) | 3 | 7 / 46 (0.15x) | `verified` | [broken_double_release.gno](escrow/broken_double_release.gno) | Double release / release after refund | Yes |
| [pausable](pausable/pausable.gno) | 5 | 11 / 38 (0.29x) | `verified` | [broken_unauth_pause.gno](pausable/broken_unauth_pause.gno) | Unauthorized `Unpause` missing owner check | Yes |
| [feetoken](feetoken/feetoken.gno) | 2 | 6 / 23 (0.26x) | `verified` | [broken_fee_leak.gno](feetoken/broken_fee_leak.gno) | Fee-split supply inflation (`recipient += amount` + `treasury += fee`) | Yes |
| [voting](voting/voting.gno) | 5 | 9 / 30 (0.30x) | `verified` | [broken_quorum_overflow.gno](voting/broken_quorum_overflow.gno) | Ballot stuffing exceeding `totalVoters` | Yes |

- **AI pass@2**: 5/5 realms verified non-vacuously on live Silicon + Z3 (`19/19` functions, `0` manual `unfold`/`fold`, average `0.26` spec lines per code line); 5/5 security bugs caught with concrete counterexamples and runnable `*_repro_test.gno` witnesses.
- **Key AI-loop finding** (folded back into `skills/gnoprove-realm/SKILL.md`): `// @ invariant T(x): E` auto-grants permissions for every field referenced in `E`, so including non-empty address/state guards (`c.owner != ""`, `(p.closed || !p.closed)`) eliminates manual `owns`/`reads` lines across all methods.

## Real-World Gno Realm Templates (`avl.Tree`, `ownable`, `chain/banker`, `cur realm`)

Three full Gno realms using `// PKGPATH:`, crossing `cur realm`, `speclib` modules (`avl/ledger`, `std/realm`, `ownable/owner`, `chain/banker`), and realm-level `// @ invariant` — all proved live under `gnoprove -audit`.
`conditional` is a full proof too; the realm uses more of Gno than the [tested range](../../docs/vm-core.md#2-the-tested-range) holds:

| Realm | Gno Features Used | Functions | Good Verdict | Broken Mutant Caught | Repro |
|---|---|---:|---|---|---|
| [avl_vault](realms/avl_vault/avl_vault.gno) | `avl.Tree`, `cur realm`, `callerOf(cur)`, `nopanic` | 4 | `conditional` | [broken_unauth_withdraw.gno](realms/avl_vault/broken_unauth_withdraw.gno) — attacker-supplied `from` drains another user | Yes |
| [ownable_treasury](realms/ownable_treasury/ownable_treasury.gno) | `p/nt/ownable/v0`, `avl.Tree`, `cur realm`, `Owned(admin)` | 3 | `conditional` | [broken_missing_owner_check.gno](realms/ownable_treasury/broken_missing_owner_check.gno) — missing `admin.OwnedBy` check | Yes |
| [banker_escrow](realms/banker_escrow/banker_escrow.gno) | `chain/banker`, `SendCoins`, `ugnot` backing & `coinTotal` | 2 | `conditional` | [broken_unbacked_payout.gno](realms/banker_escrow/broken_unbacked_payout.gno) — sends `ugnot` without reducing `owed` | Yes |
| [sys_cla](realms/sys_cla/cla.gno) | Production `gno.land/r/sys/cla` (`addrset.Set`, `chain.Emit`, `cur realm`, [certificate.json](realms/sys_cla/certificate.json)) | 3 | `conditional` | [broken_wrong_hash.gno](realms/sys_cla/broken_wrong_hash.gno) — accepts arbitrary CLA hash | Yes |
| [reentrancy_guard](realms/reentrancy_guard/reentrancy_guard.gno) | Callback slot `//@ slot` + `//@ noreentry busy` lock | 2 | `conditional` | [broken_no_guard.gno](realms/reentrancy_guard/broken_no_guard.gno) — missing latch allows re-entrant mutation | Yes |
| [sys_validators](realms/sys_validators/validators.gno) | Production `gno.land/r/sys/validators/v0` ([certificate.json](realms/sys_validators/certificate.json)) | 3 | `conditional` | [broken_wrong_validator.gno](realms/sys_validators/broken_wrong_validator.gno) — returns wrong validator address | Yes |
| [disperse](disperse/disperse.gno) | Slice `range` batch summation with overflow protection | 1 | `verified` | [broken_overflow.gno](disperse/broken_overflow.gno) — missing 64-bit overflow check in loop | Yes |
| [defi_foo20](realms/defi_foo20/foo20.gno) | Hardened production `gno.land/r/demo/defi/foo20` (`grc20/ledger`, `ownable/owner`, [certificate.json](realms/defi_foo20/certificate.json)) | 5 | `conditional` | [broken_unauth_mint.gno](realms/defi_foo20/broken_unauth_mint.gno) — unauthorized minting missing owner check | Yes |
