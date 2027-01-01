## gnoprove Audit (examples/wave4/gnoprove.toml) — ❌ FAILED

| Target | Verdict | Functions Covered | Findings | GnoVM Repro |
| --- | --- | ---: | ---: | --- |
| `p/demo/gnorkle/agent/v0` | ✅ `experimental_pass` | 5 | 0 | — |
| `r/gov/dao/loader/v0` | ✅ `experimental_pass` | 1 | 0 | — |
| `p/sunspirit/md/v0` | ✅ `experimental_pass` | 27 | 0 | — |
| `p/nt/testutils/v0` | ✅ `experimental_pass` | 7 | 0 | — |
| `p/nt/grc20/v0` | ✅ `experimental_pass` | 39 | 0 | — |
| `r/tests/vm/crossrealm_e` | ✅ `experimental_pass` | 5 | 0 | — |
| `r/tests/vm/crossrealm_d` | ✅ `experimental_pass` | 6 | 0 | — |
| `r/tests/vm/subhost` | ✅ `experimental_pass` | 3 | 0 | — |
| `r/tests/vm/subtests` | ✅ `experimental_pass` | 6 | 0 | — |
| `p/demo/tests/v0` | ❌ `strict_ai_rejected` | 9 | 6 | — |

**Total:** 108 function(s) covered, 6 finding(s).

### Passing, but outside the tested range

- `p/demo/gnorkle/agent/v0`: objects of another package, a function of another package that is not on the list, interface values, library models in a rule, helpers of the rules
- `r/gov/dao/loader/v0`: objects of another package, calls to another realm, library models in a rule
- `p/sunspirit/md/v0`: a function of another package that is not on the list, interface values
- `p/nt/testutils/v0`: interface values, a function of another package that is not on the list, function values, library models in a rule
- `p/nt/grc20/v0`: a struct or array inside another value, interface values, function values, an object with two holders, a function of another package that is not on the list, objects of another package, library models in a rule, helpers of the rules, promises about callbacks, a rule of a form that is not tested, steps written for the prover
- `r/tests/vm/subhost`: a realm value that is kept, a function of another package that is not on the list, calls to another realm, library models in a rule
- `r/tests/vm/subtests`: function values, a function of another package that is not on the list, objects of another package, library models in a rule

### Findings & Root-Cause Triage

- **[`strict_ai_violation`]** `examples/gno.land/p/demo/tests/v0/tests.gno` (`package`): assumed function body "ModifyTestRealmObject2a" is disallowed under -strict-ai
  - *Fix hint:* Remove the assume marker so the function body is verified.
- **[`strict_ai_violation`]** `examples/gno.land/p/demo/tests/v0/tests.gno` (`package`): assumed function body "ModifyTestRealmObject2b" is disallowed under -strict-ai
  - *Fix hint:* Remove the assume marker so the function body is verified.
- **[`strict_ai_violation`]** `examples/gno.land/p/demo/tests/v0/tests.gno` (`package`): assumed function body "ModifyTestRealmObject2c" is disallowed under -strict-ai
  - *Fix hint:* Remove the assume marker so the function body is verified.
- **[`translator_refusal`]** `examples/gno.land/p/demo/tests/v0:54` (`package`): unsupported: ModifyTestRealmObject2a may write a variable of this package, or what one refers to (tests.gno:55): a /p/ package cannot change after it has started, and the VM stops such a run
- **[`translator_refusal`]** `examples/gno.land/p/demo/tests/v0:58` (`package`): unsupported: ModifyTestRealmObject2b may write a variable of this package, or what one refers to (tests.gno:59): a /p/ package cannot change after it has started, and the VM stops such a run
- **[`translator_refusal`]** `examples/gno.land/p/demo/tests/v0:62` (`package`): unsupported: ModifyTestRealmObject2c may write a variable of this package, or what one refers to (tests.gno:63): a /p/ package cannot change after it has started, and the VM stops such a run
