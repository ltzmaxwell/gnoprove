## gnoprove Audit (examples/wave3/gnoprove.toml) — ❌ FAILED

| Target | Verdict | Functions Covered | Findings | GnoVM Repro |
| --- | --- | ---: | ---: | --- |
| `r/sys/names` | ❌ `strict_ai_rejected` | 8 | 2 | — |
| `r/docs/security_patterns` | ✅ `experimental_pass` | 6 | 0 | — |
| `r/sys/txfees` | ❌ `failed` | 1 | 1 | — |
| `r/demo/draftrealm` | ✅ `experimental_pass` | 1 | 0 | — |
| `p/nt/markdown/foreign/v0` | ❌ `strict_ai_rejected` | 8 | 7 | — |
| `p/mason/md/v0` | ✅ `experimental_pass` | 9 | 0 | — |
| `p/nt/nestedpkg/v0` | ✅ `experimental_pass` | 7 | 0 | — |
| `p/demo/gnorkle/storage/simple/v0` | ✅ `experimental_pass` | 4 | 0 | — |
| `p/demo/gnorkle/ingesters/single/v0` | ✅ `experimental_pass` | 3 | 0 | — |
| `p/demo/gnorkle/message/v0` | ✅ `experimental_pass` | 3 | 0 | — |

**Total:** 50 function(s) covered, 10 finding(s).

### Findings & Root-Cause Triage

- **[`strict_ai_violation`]** `examples/gno.land/r/sys/names/render.gno` (`package`): assumed function body "ProposeSetPaused" is disallowed under -strict-ai
  - *Fix hint:* Remove the assume marker so the function body is verified.
- **[`translator_refusal`]** `examples/gno.land/r/sys/names:182` (`package`): unsupported: passing the realm value cur to dao.NewProposalRequestWithFilter, which may store it in package state: realm values are ephemeral ("cannot persist realm value")
- **[`contract_violation`]** `examples/gno.land/r/sys/txfees:8` (`Render`): [0] Assert might fail. Assertion rlm(banker_Banker_GetCoins(banker_, realmAddr)) == 1 might not hold.
  <details><summary>Step-by-step counterexample trace</summary>

  ```text
  1. Call & state in Render: balance = "e", output = "e"
  2. Returned: result = "e"
  3. Failed check: [0] Assert might fail. Assertion rlm(banker_Banker_GetCoins(banker_, realmAddr)) == 1 might not hold.
  ```
  </details>
  - *Fix hint:* Only mutate objects owned by this realm; ensure the target is allocated by this realm or guarded by `owned(...)`.
- **[`strict_ai_violation`]** `examples/gno.land/p/nt/markdown/foreign/v0/foreign.gno` (`package`): assumed function body "wrapForeign" is disallowed under -strict-ai
  - *Fix hint:* Remove the assume marker so the function body is verified.
- **[`translator_refusal`]** `examples/gno.land/p/nt/markdown/foreign/v0:131` (`package`): an opaque call inside a loop with a quantified invariant: this is unsupported
  - *Fix hint:* An opaque call inside a loop with slice/map permissions hits a Silicon snapshot limit (T254). Give the callee an explicit contract (or `//@ use` speclib module), or move the call outside the loop.
- **[`translator_refusal`]** `examples/gno.land/p/nt/markdown/foreign/v0:131` (`package`): an opaque call inside a loop with a quantified invariant: this is unsupported
  - *Fix hint:* An opaque call inside a loop with slice/map permissions hits a Silicon snapshot limit (T254). Give the callee an explicit contract (or `//@ use` speclib module), or move the call outside the loop.
- **[`translator_refusal`]** `examples/gno.land/p/nt/markdown/foreign/v0:131` (`package`): an opaque call inside a loop with a quantified invariant: this is unsupported
  - *Fix hint:* An opaque call inside a loop with slice/map permissions hits a Silicon snapshot limit (T254). Give the callee an explicit contract (or `//@ use` speclib module), or move the call outside the loop.
- **[`translator_refusal`]** `examples/gno.land/p/nt/markdown/foreign/v0:133` (`package`): an opaque call inside a loop with a quantified invariant: this is unsupported
  - *Fix hint:* An opaque call inside a loop with slice/map permissions hits a Silicon snapshot limit (T254). Give the callee an explicit contract (or `//@ use` speclib module), or move the call outside the loop.
- **[`translator_refusal`]** `examples/gno.land/p/nt/markdown/foreign/v0:133` (`package`): an opaque call inside a loop with a quantified invariant: this is unsupported
  - *Fix hint:* An opaque call inside a loop with slice/map permissions hits a Silicon snapshot limit (T254). Give the callee an explicit contract (or `//@ use` speclib module), or move the call outside the loop.
- **[`translator_refusal`]** `examples/gno.land/p/nt/markdown/foreign/v0:133` (`package`): an opaque call inside a loop with a quantified invariant: this is unsupported
  - *Fix hint:* An opaque call inside a loop with slice/map permissions hits a Silicon snapshot limit (T254). Give the callee an explicit contract (or `//@ use` speclib module), or move the call outside the loop.
