## gnoprove Audit (examples/wave5/gnoprove.toml) — ❌ FAILED

| Target | Verdict | Functions Covered | Findings | GnoVM Repro |
| --- | --- | ---: | ---: | --- |
| `p/onbloc/int256/v0` | ✅ `experimental_pass` | 48 | 0 | — |
| `r/sys/namereg/v0` | ❌ `strict_ai_rejected` | 18 | 11 | — |
| `r/tests/issue5736_common` | ❌ `failed` | 1 | 1 | — |
| `r/tests/vm/variadic` | ✅ `experimental_pass` | 3 | 0 | — |
| `r/tests/vm/persistedcap` | ✅ `experimental_pass` | 2 | 0 | — |
| `r/tests/vm/innerowner` | ✅ `experimental_pass` | 2 | 0 | — |
| `r/tests/vm/tests_foo` | ❌ `failed` | 2 | 1 | — |
| `p/demo/tests/p_closurecap/v0` | ✅ `experimental_pass` | 5 | 0 | — |
| `p/demo/tests/subtests/v0` | ✅ `experimental_pass` | 3 | 0 | — |
| `r/tests/vm/curchain_a` | ✅ `experimental_pass` | 1 | 0 | — |

**Total:** 85 function(s) covered, 13 finding(s).

### Findings & Root-Cause Triage

- **[`strict_ai_violation`]** `examples/gno.land/r/sys/namereg/v0/admin.gno` (`package`): assumed function body "NewSetPausedExecutor" is disallowed under -strict-ai
  - *Fix hint:* Remove the assume marker so the function body is verified.
- **[`strict_ai_violation`]** `examples/gno.land/r/sys/namereg/v0/admin.gno` (`package`): assumed function body "ProposeNewName" is disallowed under -strict-ai
  - *Fix hint:* Remove the assume marker so the function body is verified.
- **[`strict_ai_violation`]** `examples/gno.land/r/sys/namereg/v0/admin.gno` (`package`): assumed function body "ProposeDeleteUser" is disallowed under -strict-ai
  - *Fix hint:* Remove the assume marker so the function body is verified.
- **[`strict_ai_violation`]** `examples/gno.land/r/sys/namereg/v0/admin.gno` (`package`): assumed function body "ProposeNewRegisterPrice" is disallowed under -strict-ai
  - *Fix hint:* Remove the assume marker so the function body is verified.
- **[`strict_ai_violation`]** `examples/gno.land/r/sys/namereg/v0/admin.gno` (`package`): assumed function body "init_3" is disallowed under -strict-ai
  - *Fix hint:* Remove the assume marker so the function body is verified.
- **[`translator_refusal`]** `examples/gno.land/r/sys/namereg/v0:45` (`package`): unsupported: passing the realm value e to dao.NewProposalRequest, which may store it in package state: realm values are ephemeral ("cannot persist realm value")
- **[`translator_refusal`]** `examples/gno.land/r/sys/namereg/v0:48` (`package`): unsupported: passing the realm value e to dao.NewProposalRequest, which may store it in package state: realm values are ephemeral ("cannot persist realm value")
- **[`translator_refusal`]** `examples/gno.land/r/sys/namereg/v0:75` (`package`): unsupported: passing the realm value e to dao.NewProposalRequest, which may store it in package state: realm values are ephemeral ("cannot persist realm value")
- **[`translator_refusal`]** `examples/gno.land/r/sys/namereg/v0:97` (`package`): unsupported: passing the realm value e to dao.NewProposalRequest, which may store it in package state: realm values are ephemeral ("cannot persist realm value")
- **[`translator_refusal`]** `examples/gno.land/r/sys/namereg/v0:121` (`package`): unsupported: passing the realm value e to dao.NewProposalRequest, which may store it in package state: realm values are ephemeral ("cannot persist realm value")
- **[`translator_refusal`]** `examples/gno.land/r/sys/namereg/v0:46` (`package`): an opaque call inside a loop with a quantified invariant: this is unsupported
  - *Fix hint:* An opaque call inside a loop with slice/map permissions hits a Silicon snapshot limit (T254). Give the callee an explicit contract (or `//@ use` speclib module), or move the call outside the loop.
- **[`contract_violation`]** `examples/gno.land/r/tests/issue5736_common:17` (`DoLsh`): [0] Assert might fail. Assertion rlm(x) == (tmp0 != null ? rlm(tmp0) : 1) might not hold.
  <details><summary>Step-by-step counterexample trace</summary>

  ```text
  1. Call & state in DoLsh: n = 0
  2. Failed check: [0] Assert might fail. Assertion rlm(x) == (tmp0 != null ? rlm(tmp0) : 1) might not hold.
  ```
  </details>
  - *Fix hint:* Only mutate objects owned by this realm; ensure the target is allocated by this realm or guarded by `owned(...)`.
- **[`contract_violation`]** `examples/gno.land/r/tests/vm/tests_foo:20` (`AddFooStringer`): [0] Assert might fail. Assertion tmp2 != null ==> rlm(tmp2) == 2 might not hold.
  - *Fix hint:* Only mutate objects owned by this realm; ensure the target is allocated by this realm or guarded by `owned(...)`.
