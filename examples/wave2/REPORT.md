## gnoprove Audit (examples/wave2/gnoprove.toml) — ❌ FAILED

| Target | Verdict | Functions Covered | Findings | GnoVM Repro |
| --- | --- | ---: | ---: | --- |
| `p/nt/checkpoint/v0/checkpoint.gno` | ✅ `experimental_pass` | 9 | 0 | — |
| `p/nt/combinederr/v0` | ❌ `strict_ai_rejected` | 2 | 3 | — |
| `p/moul/txlink/v0` | ❌ `strict_ai_rejected` | 8 | 2 | — |
| `p/moul/md/v0` | ✅ `experimental_pass` | 32 | 0 | — |
| `p/nt/fqname/v0` | ✅ `experimental_pass` | 4 | 0 | — |
| `p/moul/realmpath/v0` | ✅ `experimental_pass` | 5 | 0 | — |
| `r/archive/echo` | ✅ `experimental_pass` | 1 | 0 | — |
| `r/sys/users/init` | ✅ `experimental_pass` | 2 | 0 | — |
| `r/demo/defi/foo20` | ✅ `experimental_pass` | 12 | 0 | — |
| `r/gnops/valopers/proposal` | ✅ `experimental_pass` | 4 | 0 | — |

**Total:** 79 function(s) covered, 5 finding(s).

### Findings & Root-Cause Triage

- **[`strict_ai_violation`]** `examples/gno.land/p/nt/combinederr/v0/combinederr.gno` (`package`): assumed function body "CombinedError_Error" is disallowed under -strict-ai
  - *Fix hint:* Remove the assume marker so the function body is verified.
- **[`translator_refusal`]** `examples/gno.land/p/nt/combinederr/v0:19` (`package`): an opaque call inside a loop with a quantified invariant: this is unsupported
  - *Fix hint:* An opaque call inside a loop with slice/map permissions hits a Silicon snapshot limit (T254). Give the callee an explicit contract (or `//@ use` speclib module), or move the call outside the loop.
- **[`translator_refusal`]** `examples/gno.land/p/nt/combinederr/v0:19` (`package`): an opaque call inside a loop with a quantified invariant: this is unsupported
  - *Fix hint:* An opaque call inside a loop with slice/map permissions hits a Silicon snapshot limit (T254). Give the callee an explicit contract (or `//@ use` speclib module), or move the call outside the loop.
- **[`strict_ai_violation`]** `examples/gno.land/p/moul/txlink/v0/txlink.gno` (`package`): assumed function body "Realm_Call" is disallowed under -strict-ai
  - *Fix hint:* Remove the assume marker so the function body is verified.
- **[`translator_refusal`]** `examples/gno.land/p/moul/txlink/v0:166` (`package`): an opaque call inside a loop with a quantified invariant: this is unsupported
  - *Fix hint:* An opaque call inside a loop with slice/map permissions hits a Silicon snapshot limit (T254). Give the callee an explicit contract (or `//@ use` speclib module), or move the call outside the loop.
