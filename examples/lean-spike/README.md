# Lean 4 Companion: Nonlinear DeFi Math, Whole PR #6495, Whole PR #6580 & PR #6062

This standalone Lean 4 suite (**94 public machine-checked theorems**, zero Mathlib, zero `sorry`, zero warnings; verified in CI via `lean -DwarningAsError=true`) covers the formal trust base complementing **gnoprove** (Viper/Silicon + Z3):

1. **`GnoMath.lean`** (14 theorems) — pure nonlinear DeFi & realm math backing `speclib/math/defi.spec`.
2. **`Interrealm6495.lean`** (31 theorems) — whole mechanization of [gnolang/gno#6495](https://github.com/gnolang/gno/pull/6495) (`callstart.go`, `lend.go`, `crossingfn.go`, transitive R2-save `Finalize`, `IsCurrent`/`Previous`/`Realm.Sub`, and `panic`/`recover` unwinding).
3. **`InterrealmV3_6580.lean`** (39 theorems) — whole mechanization of [gnolang/gno#6580](https://github.com/gnolang/gno/pull/6580) (`interrealm_v3_static.md` §3–§11 + `interrealm_runtime.go` D1 `v3ReadOnly`/`v3Epoch`, transitive `stampCrossingValues`, `resolveV3ConcreteMethod` commit `7b40fb70`, transitive `0.10→0.9` D1 graph mark, and full core-calculus Subject Reduction, Write Isolation, Progress & Multi-Step Soundness).
4. **`OriginSendBankerPin.lean`** (10 theorems) — formalization of `gnovm/adr/pr6062_originsend_banker_lifetime.md` (unstorability, cross-tx replay closure, payee-only counterexample, and treasury solvency).

## 1. `GnoMath.lean` (14 Nonlinear DeFi & Realm Math Theorems)

| Family | Theorem | Property Proved |
| --- | --- | --- |
| **Linear Grant Vesting** | `vesting_le_total` | `(totalGrant * elapsed) / duration ≤ totalGrant` |
| | `vesting_monotone` | `e1 ≤ e2 → vested(e1) ≤ vested(e2)` |
| | `vesting_no_i64_overflow` | `totalGrant ≤ 10^9 ∧ duration ≤ 10^9 → totalGrant * elapsed < 2^63` |
| **Constant-Product AMM** | `amm_swap_never_drains` | `(y * dx) / (x + dx) < y` (reserve can never be drained) |
| | `amm_k_non_decreasing` | `x * y ≤ (x + dx) * (y - dy)` (invariant `k` never drops under floor division) |
| | `amm_fee_swap_never_drains` | Fee-adjusted swap (`feeBps`) can never drain reserve `y` |
| | `amm_fee_k_non_decreasing` | Fee-adjusted swap preserves `x * y ≤ (x + dx) * (y - dy)` |
| | `amm_fee_reduces_output` | Charging a fee never yields more output than a zero-fee swap |
| **Vault / LP Shares** | `lp_burn_le_reserve` | Burning `shares ≤ totalShares` never withdraws more than `reserve` |
| | `lp_round_trip_no_free_money` | Deposit `d` → mint `s` → burn `s` returns `≤ d` (no rounding arbitrage) |
| **Basis-Points Fees** | `bps_fee_le_amount` | `(amount * feeBps) / 10000 ≤ amount` when `feeBps ≤ 10000` |
| | `bps_fee_split_conserves` | `fee + (amount - fee) = amount` (zero dust lost or created) |
| **Overflow-Safe Midpoint** | `safe_midpoint_bounds` | `lo ≤ lo + (hi - lo) / 2 ≤ hi` (fixes `p/nt/checkpoint/v0` `lo + hi` overflow) |
| | `safe_midpoint_eq_avg` | `lo + (hi - lo) / 2 = (lo + hi) / 2` mathematically |

## 2. `Interrealm6495.lean` (10 PR #6495 Interrealm Security Theorems)

| Rule | Theorem | Property Proved |
| --- | --- | --- |
| **R1** | `r1_cross_non_crossing_rejected` | Cross-calling a non-crossing function always returns `startNotCrossing` |
| **R4** | `r4_external_cur_rejected` | Calling another realm's crossing function without `cross` always returns `startExternalCur` |
| **R1** | `r1_non_crossing_foreign_realm_readonly` | Non-crossing entry into `/r/` realm `V` from `A ≠ V` always starts `startReadOnly V` |
| **R1** | `r1_non_crossing_foreign_realm_cannot_write` | Non-crossing entry into `V` from `A ≠ V` can never write `V` |
| **R1** | `r1_view_only_preserved_for_realms` | Once `viewOnly = true`, no non-crossing `/r/` call can regain write authority |
| **R1 (Repro #1)** | `r1_handout_p_method_never_writes_victim` | Calling a `/p/` method on a handed-out `V`-owned object from `A ≠ V` never grants write authority for `V` |
| **R2 (Repro #2)** | `r2_escaped_value_call_cannot_write` | Non-crossing value call whose loan ended (`lendLive = false`) can never write any realm |
| **R2** | `r2_untrusted_iface_runs_view_only` | Untrusted foreign interface dispatch (`viaIface`, `foreign`, `!pOwned`) always runs `startView` |
| **R2** | `r2_zero_stamp_method_value_runs_view_only` | Zero-stamped method value (`viaValue`, `bindIsZero`, non-uverse) always runs `startView` |
| **R2** | `r2_foreign_p_closure_runs_view_only` | `/p/` closure created under another realm (unnamed, loan not live) always runs `startView` |

### Design-Level Goal Verification (`DesignSpec` in `Interrealm6495.lean`)

Separates the high-level **Security Goals (G1–G4)** and **Ergonomics Goals (E1–E4)** from `callstart.go` and proves refinement over arbitrary-length multi-step execution traces (`Trace s0 sN`):

| Goal | Theorem | What It Proves About the Design |
| --- | --- | --- |
| **G1 (Trace Safety)** | `design_G1_cross_to_write_trace` | Over ANY multi-step trace of ANY length, write authority for a real `/r/` realm `V` implies an active `startCross` frame for `V` is on the live call stack. |
| **G3 (R2-save)** | `design_G3_r2_save_blocks_tainted_finalize` | No object tainted during a `viewOnly` stretch can ever pass `finalize` into stored state. |
| **Trust Boundary** | `call_preserves_real_write_authority` | Explicitly surfaces why `assertBorrowedRealm` (`callstart.go:187`) is security-critical: `pOwned` `borrowTo` must be non-nil and `/p/` (`isReal = false`) so calls never re-enter genesis mode or borrow a `/r/` realm. |
| **E1 (Own Helper)** | `design_E1_own_realm_helper_writes` | Inside `cross`, calling `V`'s own non-crossing helper preserves `canWrite V`. |
| **E2 (Lent Callback)** | `design_E2_lent_library_callback_chain_writes` | 2-hop trace `V → named /p/ helper → lent V callback` preserves `canWrite V` with zero `cross` ceremony. |
| **E3 (Stdlib)** | `design_E3_stdlib_writes_caller_buffer` | Direct stdlib methods (`base64.Encode(dst, src)`) preserve `canWrite V`. |
| **E4 (Crossing Closure)** | `design_E4_crossing_closure_writes_owner` | Calling a crossing closure of `V` with `cross` enters `canWrite V` from any caller (even foreign or `viewOnly`). |

### Whole PR #6495 Runtime Layer (`Whole6495` in `Interrealm6495.lean`, 13 theorems)

| Subsystem | Theorems | What It Proves |
| --- | --- | --- |
| **`lend.go` Loan Table & Unwinding** | `lend_truncate_preserves_invariant`, `lend_popped_frame_loan_dead`, `lend_preserved_for_outer_frame`, `lend_crossing_epoch_blocks_reentry`, `lend_viewonly_never_live`, `lend_handoff_kills_captured_loans` | `truncateFrames` (normal `ret`, `panic`/`recover`, `goto`) preserves `LoansInvariant` and permanently kills popped loans while keeping outer loans intact; crossing epochs and `viewOnly` disable outer loans; `handOffLends` / `dropCapturedLends` kills all transitively captured loans. |
| **`crossingfn.go` & `extractCallFacts`** | `calledByValue_exact_classification`, `extractCallFacts_borrow_sound` | Exact AST call-site classification and concrete fact extraction discharging `assertBorrowedRealm` directly from `PkgStore`. |
| **Transitive R2-Save `Finalize`** | `r2_save_transitive_blocks_smuggling`, `r2_save_taint_monotone` | Any `viewOnly`-tainted descendant at arbitrary depth blocks committing an ancestor container to stored state. |
| **`IsCurrent`, `Realm.Sub` & End-to-End** | `subrealm_distinct_authority`, `popped_crossing_frame_not_current`, `whole_6495_end_to_end_soundness` | Sub-realms have disjoint write authority, popped crossing frames fail `IsCurrent`, and `WholeInvariant` (G1 + `LoansInvariant`) holds across arbitrary multi-step traces including `panicUnwind`. |

## 3. `InterrealmV3_6580.lean` (39 PR #6580 Static Type-Soundness, Runtime Seam & Core Calculus Theorems)

Machine-checks the core calculus, §7.1 Heap Invariants, `interrealm_runtime.go` (commit `7b40fb70`), and mixed `0.9`↔`0.10` version-seam guarantees of [gnolang/gno#6580](https://github.com/gnolang/gno/pull/6580):

| Law / Layer | Theorems | What It Proves |
| --- | --- | --- |
| **Deep `ro` & Laws B1/B2/R3** | `ro_idempotent`, `ro_strips_mut`, `ro_preserves_esc`, `crossable_no_mut`, `crossable_escapes`, `crossable_no_realm_struct`, `ro_deref_never_yields_mut` | Deep read-only projection strips all `mut`; `Crossable` carries no `mut`, no `scoped`/`realm`, and no realm-pinned struct values. |
| **Boundary, Alloc, Write, Bucket B & `scoped`** | `crossable_survives_realm_switch`, `alloc_fresh_preserves_invariants`, `mut_write_only_touches_owner_or_fresh`, `checked_mut_assert_sound`, `scoped_fn_cannot_escape_to_heap` | Cross-realm soundness without Rust lifetimes, fresh allocation in any mode, `{Ract, fresh}` write isolation, Bucket B `v.(mut *T)`, and `fn .scoped` non-escape. |
| **Single-Object & Graph `0.9`↔`0.10` Seam** | `d1_mark_blocks_v09_write`, `d1_mark_preserves_other_objects`, `d1_mark_idempotent`, `v09_write_respects_owner_and_d1`, `seam_09_to_010_mut_sound`, `foreign_stamp_cannot_forge_mut`, `d1_graph_blocks_all_reachable_v09_writes`, `d1_graph_preserves_unreachable` | Single-object and transitive graph D1 marks block aliased `0.9` writes at any depth while framing unreachable objects; Crossing Stamp prevents foreign `mut` forgery. |
| **Exact D1 (`v3ReadOnly` + `v3Epoch`)** | `d1_v3ReadOnly_blocks_stored_and_old_fresh`, `d1_v3ReadOnly_allows_local_scratch`, `d1_postinit_immutable_pkg_rejected`, `d1_checkMutAssertOwner_sound` | Exact mirror of `checkMutAssertOwner` (`interrealm_runtime.go:205`): blocks stored/prior-epoch objects in `v3ReadOnly`, allows local scratch in current `v3Epoch`, rejects post-init `/p/`. |
| **Transitive `stampCrossingValues` (§7.2)** | `stamp_graph_closes_all_reachable_fresh`, `stamp_graph_blocks_foreign_adoption`, `stamp_graph_preserves_unreachable` | Worklist graph stamping eliminates all reachable unstamped fresh objects at arbitrary depth, closing §7.2 foreign adoption escapes. |
| **`resolveV3ConcreteMethod` (Commit `7b40fb70`)** | `resolvePathMut_iff`, `resolvePathMut_nonmut_embed_blocks_mut_recv` | `pathMut` holds iff root is `mut` AND every embedded pointer hop is `mut`; any non-`mut` embedded pointer rejects `mut`-receiver dispatch. |
| **Full Core Calculus (Preservation, Progress & Multi-Step)** | `valTyped_ro_projection`, `valTyped_monotone_heap`, `exprTyped_monotone_value_write`, `coreStep_write_isolation_and_extends`, `ro_esc_survives_realm_switch`, `valTyped_from_none`, `step_preserves_typing_and_heap`, `expr_progress`, `multistep_foreign_realm_immutable`, `multistep_scoped_confinement` | Full small-step operational semantics (`CoreStep`/`CoreMultiStep`) covering `alloc`, `ro`/`mut` read, `mut` write, `crossCall`, `upcastAny`, Bucket B `assertMut`, `mut` interface dispatch, and `panic`/`recover` — proving **Subject Reduction**, **Progress**, **Multi-Step Foreign Realm Immutability**, and **Multi-Step Scoped-Confinement**. |

## 4. `OriginSendBankerPin.lean` (10 PR #6062 OriginSend Banker Lifetime & Solvency Theorems)

Machine-checks the security design, attack closure, rejected alternative, and treasury solvency invariants in `gnovm/adr/pr6062_originsend_banker_lifetime.md`:

| Property | Theorem | What It Proves |
| --- | --- | --- |
| **Unstorability** | `originsend_cannot_be_stored`, `other_bankers_remain_storable` | `OriginSend` bankers carry a live realm handle (blocked from realm storage before any coins move); `RealmSend`/`Readonly`/`RealmIssue` remain storable. |
| **Attack Closure** | `same_tx_delegation_succeeds`, `cross_tx_rearm_attack_impossible` | Same-tx delegation works cleanly, while cross-tx replay (1-coin → 500,000-coin drain) is impossible. |
| **Alternative Refuted** | `payee_only_defense_insufficient` | Formal witness proving checking `payee == owner` alone still allows a stored banker to drain 500,000 coins when an innocent user deposits to the same vault. |
| **Defense-in-Depth** | `fail_closed_missing_handle`, `wrong_payee_rejected`, `envelope_spend_bounded` | Missing handles fail closed, wrong payees are rejected, and cumulative spend never exceeds `env.amount`. |
| **Treasury Solvency** | `treasury_balance_floor`, `delegated_spend_conserves_total_coins` | No `OriginSend` spend can ever dip into a realm's pre-transaction treasury balance, and total coins are conserved. |

## Run Locally

```sh
lean examples/lean-spike/GnoMath.lean
lean examples/lean-spike/Interrealm6495.lean
lean examples/lean-spike/InterrealmV3_6580.lean
lean examples/lean-spike/OriginSendBankerPin.lean
```

Exit code `0` with no output means every theorem is machine-checked by Lean 4's kernel with zero `sorry` and zero warnings.
