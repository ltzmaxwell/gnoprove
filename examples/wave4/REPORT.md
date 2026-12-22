## gnoprove Audit (examples/wave4/gnoprove.toml) — ❌ FAILED

| Target | Verdict | Functions Covered | Findings | GnoVM Repro |
| --- | --- | ---: | ---: | --- |
| `p/demo/gnorkle/agent/v0` | ✅ `experimental_pass` | 5 | 0 | — |
| `r/gov/dao/loader/v0` | ✅ `experimental_pass` | 1 | 0 | — |
| `p/sunspirit/md/v0` | ❌ `failed` | 27 | 4 | — |
| `p/nt/testutils/v0` | ✅ `experimental_pass` | 7 | 0 | — |
| `p/nt/grc20/v0` | ❌ `refused` | 39 | 3 | — |
| `r/tests/vm/crossrealm_e` | ✅ `experimental_pass` | 5 | 0 | — |
| `r/tests/vm/crossrealm_d` | ✅ `experimental_pass` | 6 | 0 | — |
| `r/tests/vm/subhost` | ✅ `experimental_pass` | 3 | 0 | — |
| `r/tests/vm/subtests` | ✅ `experimental_pass` | 6 | 0 | — |
| `p/demo/tests/v0` | ✅ `experimental_pass` | 12 | 0 | — |

**Total:** 111 function(s) covered, 7 finding(s).

### Findings & Root-Cause Triage

- **[`missing_permission`]** `examples/gno.land/p/sunspirit/md/v0:76` (`BulletList`): [0] Exhale might fail. There might be insufficient permission to access sb_c.strings_Builder_buf
  <details><summary>Step-by-step counterexample trace</summary>

  ```text
  1. Call & state in BulletList: len(items) = 11932, i_range = 5259
  2. Failed check: [0] Exhale might fail. There might be insufficient permission to access sb_c.strings_Builder_buf
  ```
  </details>
  - *Fix hint:* Add `//@ owns(...)` or `//@ reads(...)` for the accessed field/object, or run with `-auto-fold` / add `//@ unfold` if it lives inside a predicate.
- **[`missing_permission`]** `examples/gno.land/p/sunspirit/md/v0:85` (`OrderedList`): [1] Exhale might fail. There might be insufficient permission to access sb_c.strings_Builder_buf
  <details><summary>Step-by-step counterexample trace</summary>

  ```text
  1. Call & state in OrderedList: len(items) = 9223372036854769121, i = 9223372036854768881
  2. Failed check: [1] Exhale might fail. There might be insufficient permission to access sb_c.strings_Builder_buf
  ```
  </details>
  - *Fix hint:* Add `//@ owns(...)` or `//@ reads(...)` for the accessed field/object, or run with `-auto-fold` / add `//@ unfold` if it lives inside a predicate.
- **[`missing_permission`]** `examples/gno.land/p/sunspirit/md/v0:94` (`TodoList`): [2] Exhale might fail. There might be insufficient permission to access sb_c.strings_Builder_buf
  <details><summary>Step-by-step counterexample trace</summary>

  ```text
  1. Before call: len(done) = 20885
  2. Call & state in TodoList: len(items) = 13106, len(done) = 13106, i = 10079, checkbox = "x"
  3. Failed check: [2] Exhale might fail. There might be insufficient permission to access sb_c.strings_Builder_buf
  ```
  </details>
  - *Fix hint:* Add `//@ owns(...)` or `//@ reads(...)` for the accessed field/object, or run with `-auto-fold` / add `//@ unfold` if it lives inside a predicate.
- **[`missing_permission`]** `examples/gno.land/p/sunspirit/md/v0:108` (`Blockquote`): [3] Exhale might fail. There might be insufficient permission to access sb_c.strings_Builder_buf
  <details><summary>Step-by-step counterexample trace</summary>

  ```text
  1. Call & state in Blockquote: len(lines) = 959, i_range = 334
  2. Failed check: [3] Exhale might fail. There might be insufficient permission to access sb_c.strings_Builder_buf
  ```
  </details>
  - *Fix hint:* Add `//@ owns(...)` or `//@ reads(...)` for the accessed field/object, or run with `-auto-fold` / add `//@ unfold` if it lives inside a predicate.
- **[`translator_refusal`]** `examples/gno.land/p/nt/grc20/v0` (`package`): unsupported: the invariant `PrivateLedger(led): led.totalSupply == total(led.balances)`, because the parameter t of IsCanonicalTeller holds a PrivateLedger; a type invariant needs every PrivateLedger to be a direct receiver, parameter or result
- **[`translator_refusal`]** `examples/gno.land/p/nt/grc20/v0` (`package`): unsupported: the invariant `PrivateLedger(led): forall k string :: {bal(led.balances, k)} bal(led.balances, k) <= led.totalSupply`, because the parameter t of IsCanonicalTeller holds a PrivateLedger; a type invariant needs every PrivateLedger to be a direct receiver, parameter or result
- **[`translator_refusal`]** `examples/gno.land/p/nt/grc20/v0` (`package`): unsupported: the invariant `PrivateLedger(led): forall k string :: {bal(led.balances, k)} bal(led.balances, k) >= 0`, because the parameter t of IsCanonicalTeller holds a PrivateLedger; a type invariant needs every PrivateLedger to be a direct receiver, parameter or result
