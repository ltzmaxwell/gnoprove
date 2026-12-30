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
| `r/demo/defi/foo20` | ❌ `strict_ai_rejected` | 8 | 9 | — |
| `r/gnops/valopers/proposal` | ✅ `experimental_pass` | 4 | 0 | — |

**Total:** 75 function(s) covered, 14 finding(s).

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
- **[`strict_ai_violation`]** `examples/gno.land/r/demo/defi/foo20/foo20.gno` (`package`): assumed function body "init" is disallowed under -strict-ai
  - *Fix hint:* Remove the assume marker so the function body is verified.
- **[`strict_ai_violation`]** `examples/gno.land/r/demo/defi/foo20/foo20.gno` (`package`): assumed function body "Faucet" is disallowed under -strict-ai
  - *Fix hint:* Remove the assume marker so the function body is verified.
- **[`strict_ai_violation`]** `examples/gno.land/r/demo/defi/foo20/foo20.gno` (`package`): assumed function body "Mint" is disallowed under -strict-ai
  - *Fix hint:* Remove the assume marker so the function body is verified.
- **[`strict_ai_violation`]** `examples/gno.land/r/demo/defi/foo20/foo20.gno` (`package`): assumed function body "Burn" is disallowed under -strict-ai
  - *Fix hint:* Remove the assume marker so the function body is verified.
- **[`translator_refusal`]** `examples/gno.land/r/demo/defi/foo20` (`package`): unsupported: invariant privateLedger != nil ==> acc(Ledger(privateLedger)) names privateLedger, which left the realm by an exported package variable (as Token) and may change between transactions (borrow rule #2); state it as a type invariant of (*grc20.Token, *grc20.PrivateLedger) (T105+) or drop it
- **[`translator_refusal`]** `examples/gno.land/r/demo/defi/foo20:25` (`package`): unsupported: privateLedger.Mint may write receiver.balances.node.leftNode, which may be another realm's object and has no form a check can take: the VM rejects that write
- **[`translator_refusal`]** `examples/gno.land/r/demo/defi/foo20:58` (`package`): unsupported: privateLedger.Mint may write receiver.balances.node.leftNode, which may be another realm's object and has no form a check can take: the VM rejects that write
- **[`translator_refusal`]** `examples/gno.land/r/demo/defi/foo20:63` (`package`): unsupported: privateLedger.Mint may write receiver.balances.node.leftNode, which may be another realm's object and has no form a check can take: the VM rejects that write
- **[`translator_refusal`]** `examples/gno.land/r/demo/defi/foo20:68` (`package`): unsupported: privateLedger.Burn may write receiver.balances.node.leftNode, which may be another realm's object and has no form a check can take: the VM rejects that write
