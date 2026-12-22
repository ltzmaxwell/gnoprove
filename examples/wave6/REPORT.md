## gnoprove Audit (examples/wave6/gnoprove.toml) — ❌ FAILED

| Target | Verdict | Functions Covered | Findings | GnoVM Repro |
| --- | --- | ---: | ---: | --- |
| `r/gnoland/blog` | ❌ `strict_ai_rejected` | 23 | 2 | — |
| `r/tests/vm/crossrealm_f` | ❌ `failed` | 5 | 1 | — |
| `r/tests/issue5736_bar` | ✅ `experimental_pass` | 1 | 0 | — |
| `r/tests/vm/test20` | ✅ `experimental_pass` | 1 | 0 | — |
| `p/nt/grc721/royalty/v0` | ❌ `failed` | 18 | 2 | — |
| `p/nt/grc721/metadata/v0` | ❌ `failed` | 13 | 3 | — |
| `p/nt/grc721/enumerable/v0` | ❌ `failed` | 15 | 2 | — |
| `p/leon/coinsort/v0` | ✅ `experimental_pass` | 8 | 0 | — |
| `p/moul/mdtable/v0` | ✅ `experimental_pass` | 2 | 0 | — |
| `p/demo/tests/launderattack/v0` | ✅ `experimental_pass` | 14 | 0 | — |

**Total:** 100 function(s) covered, 10 finding(s).

### Findings & Root-Cause Triage

- **[`strict_ai_violation`]** `examples/gno.land/r/gnoland/blog/admin.gno` (`package`): assumed function body "NewPostProposalRequest" is disallowed under -strict-ai
  - *Fix hint:* Remove the assume marker so the function body is verified.
- **[`translator_refusal`]** `examples/gno.land/r/gnoland/blog:57` (`package`): unsupported: passing the realm value e to dao.NewProposalRequest, which may store it in package state: realm values are ephemeral ("cannot persist realm value")
- **[`contract_violation`]** `examples/gno.land/r/tests/vm/crossrealm_f:17` (`Add`): [0] Assert might fail. Assertion len(entries) < cap(entries) ==> rlm(entries) == 1 might not hold.
  - *Fix hint:* Only mutate objects owned by this realm; ensure the target is allocated by this realm or guarded by `owned(...)`.
- **[`contract_violation`]** `examples/gno.land/p/nt/grc721/royalty/v0:14` (`NewRoyalty`): [0] Postcondition of NewRoyalty might not hold. Assertion result.st == result1.st might not hold.
  <details><summary>Step-by-step counterexample trace</summary>

  ```text
  1. Call & state in NewRoyalty: maxBps = 38, st.hasDefault = false, st.maxBps = 0
  2. Failed check: [0] Postcondition of NewRoyalty might not hold. Assertion result.st == result1.st might not hold.
  ```
  </details>
  - *Fix hint:* Check the counterexample values (`where:`); either fix the implementation bug, strengthen `//@ requires`, or add a loop `//@ invariant`.
- **[`missing_permission`]** `examples/gno.land/p/nt/grc721/royalty/v0:110` (`Ledger_SetTokenRoyalty`): [1] Method call might fail. There might be insufficient permission to access led.core
  <details><summary>Step-by-step counterexample trace</summary>

  ```text
  1. Call & state in Ledger_SetTokenRoyalty: bps = 0
  2. Failed check: [1] Method call might fail. There might be insufficient permission to access led.core
  ```
  </details>
  - *Fix hint:* Add `//@ owns(...)` or `//@ reads(...)` for the accessed field/object, or run with `-auto-fold` / add `//@ unfold` if it lives inside a predicate.
- **[`contract_violation`]** `examples/gno.land/p/nt/grc721/metadata/v0:13` (`NewMetadata`): [0] Postcondition of NewMetadata might not hold. Assertion result.st == result1.st might not hold.
  - *Fix hint:* Check the counterexample values (`where:`); either fix the implementation bug, strengthen `//@ requires`, or add a loop `//@ invariant`.
- **[`missing_permission`]** `examples/gno.land/p/nt/grc721/metadata/v0:58` (`Ledger_SetTokenURI`): [1] Assignment might fail. There might be insufficient permission to access led.st.storage_uris
  - *Fix hint:* Add `//@ owns(...)` or `//@ reads(...)` for the accessed field/object, or run with `-auto-fold` / add `//@ unfold` if it lives inside a predicate.
- **[`missing_permission`]** `examples/gno.land/p/nt/grc721/metadata/v0:76` (`Ledger_SetTokenMetadata`): [2] Assignment might fail. There might be insufficient permission to access led.st.storage_data
  - *Fix hint:* Add `//@ owns(...)` or `//@ reads(...)` for the accessed field/object, or run with `-auto-fold` / add `//@ unfold` if it lives inside a predicate.
- **[`contract_violation`]** `examples/gno.land/p/nt/grc721/enumerable/v0:11` (`NewEnumerable`): [0] Postcondition of NewEnumerable might not hold. Assertion result.st == result1.st might not hold.
  - *Fix hint:* Check the counterexample values (`where:`); either fix the implementation bug, strengthen `//@ requires`, or add a loop `//@ invariant`.
- **[`contract_violation`]** `examples/gno.land/p/nt/grc721/enumerable/v0:127` (`Ledger_removeFromOwner`): [1] Postcondition of Ledger_removeFromOwner might not hold. Assertion (forall k: Seq[Int] :: { stored(led.st.storage_owned, k) } k != gno0p9_address_String(owner) ==> (typeOf(stored(led.st.storage_owned, k)) == -6 && typeOf(old(stored(led.st.storage_owned, k))) == -6 ? fEq(unboxFlt(stored(led.st.storage_owned, k)), unboxFlt(old(stored(led.st.storage_owned, k)))) : (typeOf(stored(led.st.storage_owned, k)) == -5 && typeOf(old(stored(led.st.storage_owned, k))) == -5 ? fEq(unboxFlt(stored(led.st.storage_owned, k)), unboxFlt(old(stored(led.st.storage_owned, k)))) : ifaceRefEq(stored(led.st.storage_owned, k), old(stored(led.st.storage_owned, k)))))) might not hold.
  <details><summary>Step-by-step counterexample trace</summary>

  ```text
  1. Call & state in Ledger_removeFromOwner: len(v.ids) = 4148, len(list.ids) = 4148, idx = 0, last = 0
  2. Failed check: [1] Postcondition of Ledger_removeFromOwner might not hold. Assertion (forall k: Seq[Int] :: { stored(led.st.storage_owned, k) } k != gno0p9_address_String(owner) ==> (typeOf(stored(led.st.storage_owned, k)) == -6 && typeOf(old(stored(led.st.storage_owned, k))) == -6 ? fEq(unboxFlt(stored(led.st.storage_owned, k)), unboxFlt(old(stored(led.st.storage_owned, k)))) : (typeOf(stored(led.st.storage_owned, k)) == -5 && typeOf(old(stored(led.st.storage_owned, k))) == -5 ? fEq(unboxFlt(stored(led.st.storage_owned, k)), unboxFlt(old(stored(led.st.storage_owned, k)))) : ifaceRefEq(stored(led.st.storage_owned, k), old(stored(led.st.storage_owned, k)))))) might not hold.
  ```
  </details>
  - *Fix hint:* Check the counterexample values (`where:`); either fix the implementation bug, strengthen `//@ requires`, or add a loop `//@ invariant`.
