## gnoprove Audit (examples/wave2/gnoprove.toml) — ❌ FAILED

| Target | Verdict | Functions Covered | Findings | GnoVM Repro |
| --- | --- | ---: | ---: | --- |
| `p/nt/checkpoint/v0/checkpoint.gno` | ✅ `experimental_pass` | 9 | 0 | — |
| `p/nt/combinederr/v0` | ❌ `strict_ai_rejected` | 2 | 3 | — |
| `p/moul/txlink/v0` | ❌ `failed` | 9 | 1 | — |
| `p/moul/md/v0` | ✅ `experimental_pass` | 32 | 0 | — |
| `p/nt/fqname/v0` | ✅ `experimental_pass` | 4 | 0 | — |
| `p/moul/realmpath/v0` | ✅ `experimental_pass` | 5 | 0 | — |
| `r/archive/echo` | ✅ `experimental_pass` | 1 | 0 | — |
| `r/sys/users/init` | ✅ `experimental_pass` | 2 | 0 | — |
| `r/demo/defi/foo20` | ❌ `refused` | 12 | 1 | — |
| `r/gnops/valopers/proposal` | ❌ `failed` | 4 | 1 | — |

**Total:** 80 function(s) covered, 6 finding(s).

### Findings & Root-Cause Triage

- **[`strict_ai_violation`]** `examples/gno.land/p/nt/combinederr/v0/combinederr.gno` (`package`): assumed function body "CombinedError_Error" is disallowed under -strict-ai
  - *Fix hint:* Remove the assume marker so the function body is verified.
- **[`translator_refusal`]** `examples/gno.land/p/nt/combinederr/v0:19` (`package`): an opaque call inside a loop with a quantified invariant: this is unsupported
  - *Fix hint:* An opaque call inside a loop with slice/map permissions hits a Silicon snapshot limit (T254). Give the callee an explicit contract (or `//@ use` speclib module), or move the call outside the loop.
- **[`translator_refusal`]** `examples/gno.land/p/nt/combinederr/v0:19` (`package`): an opaque call inside a loop with a quantified invariant: this is unsupported
  - *Fix hint:* An opaque call inside a loop with slice/map permissions hits a Silicon snapshot limit (T254). Give the callee an explicit contract (or `//@ use` speclib module), or move the call outside the loop.
- **[`missing_permission`]** `examples/gno.land/p/moul/txlink/v0:149` (`Realm_Call`): [0] The precondition of method url_Values_Add might not hold. There might be insufficient permission to access values.map_Str_Ref
  <details><summary>Step-by-step counterexample trace</summary>

  ```text
  1. Call & state in Realm_Call: i = 5602
  2. Failed check: [0] The precondition of method url_Values_Add might not hold. There might be insufficient permission to access values.map_Str_Ref
  ```
  </details>
  - *Fix hint:* Add `//@ owns(...)` or `//@ reads(...)` for the accessed field/object, or run with `-auto-fold` / add `//@ unfold` if it lives inside a predicate.
- **[`translator_refusal`]** `examples/gno.land/r/demo/defi/foo20` (`package`): unsupported: invariant privateLedger != nil ==> acc(Ledger(privateLedger)) names privateLedger, which left the realm by an exported package variable (as Token) and may change between transactions (borrow rule #2); state it as a type invariant of (*grc20.Token, *grc20.PrivateLedger) (T105+) or drop it
- **[`contract_violation`]** `examples/gno.land/r/gnops/valopers/proposal:26` (`NewValidatorProposalRequest`): [0] Assert might fail. Assertion get_valopers_Valoper_v_valopers_Valoper_v_auth(valoper) != null ==> rlm(get_valopers_Valoper_v_valopers_Valoper_v_auth(valoper)) == 2 might not hold.
  <details><summary>Step-by-step counterexample trace</summary>

  ```text
  1. Call & state in NewValidatorProposalRequest: addr = "gno.land/r/gnops/", votingPower = 0, exist = true, title = "gno.land/r/gnops/", description = "gno.land/r/gnops/"
  2. Failed check: [0] Assert might fail. Assertion get_valopers_Valoper_v_valopers_Valoper_v_auth(valoper) != null ==> rlm(get_valopers_Valoper_v_valopers_Valoper_v_auth(valoper)) == 2 might not hold.
  ```
  </details>
  - *Fix hint:* Only mutate objects owned by this realm; ensure the target is allocated by this realm or guarded by `owned(...)`.
