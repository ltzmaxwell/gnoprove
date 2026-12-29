## gnoprove Audit (examples/wave7/gnoprove.toml) — ❌ FAILED

| Target | Verdict | Functions Covered | Findings | GnoVM Repro |
| --- | --- | ---: | ---: | --- |
| `p/nt/fixed/v0` | ✅ `experimental_pass` | 62 | 0 | — |
| `p/jeronimoalbi/mdform/v0` | ✅ `experimental_pass` | 11 | 0 | — |
| `p/nt/markdown/sanitize/v0` | ✅ `experimental_pass` | 34 | 0 | — |
| `p/moul/addrset/v0` | ✅ `experimental_pass` | 17 | 0 | — |
| `p/nt/addrset/v0` | ✅ `experimental_pass` | 16 | 0 | — |
| `p/nt/accesscontrol/v0` | ❌ `refused` | 4 | 12 | — |
| `p/samcrew/tablesort/v0` | ❌ `refused` | 5 | 3 | — |
| `r/demo/closuretest` | ❌ `vacuous` | 6 | 0 | — |
| `r/nt/grc20reg/v0` | ❌ `strict_ai_rejected` | 9 | 9 | — |
| `r/gnoland/coins` | ❌ `strict_ai_rejected` | 13 | 15 | — |

**Total:** 177 function(s) covered, 39 finding(s).

### Findings & Root-Cause Triage

- **[`translator_refusal`]** `examples/gno.land/p/nt/accesscontrol/v0` (`package`): in ghost declaration `pure func roleIdx(rs *Roles, r *Role) int`: pure func roleIdx takes heap-reaching parameter(s) r, rs outside any required acc(...): in Viper a pure function without permission ignores in-place mutations; add `requires acc(Pred(r), wildcard)`
- **[`translator_refusal`]** `examples/gno.land/p/nt/accesscontrol/v0` (`package`): in ghost declaration `pure func holderIdx(rs *Roles, h *avl.Tree) int`: pure func holderIdx takes heap-reaching parameter(s) h, rs outside any required acc(...): in Viper a pure function without permission ignores in-place mutations; add `requires acc(Pred(h), wildcard)`
- **[`translator_refusal`]** `examples/gno.land/p/nt/accesscontrol/v0` (`package`): in ghost declaration `pure func ownableIdx(rs *Roles, o *ownable.Ownable) int`: pure func ownableIdx takes heap-reaching parameter(s) o, rs outside any required acc(...): in Viper a pure function without permission ignores in-place mutations; add `requires acc(Pred(o), wildcard)`
- **[`translator_refusal`]** `examples/gno.land/p/nt/accesscontrol/v0:55` (`package`): in `requires forall k int :: {view(rs.Roles)[k]} 0 <= k && k < len(view(rs.Roles)) ==> view(rs.Roles)[k] != nil && roleIdx(rs, view(rs.Roles)[k]) == k && reads(view(rs.Roles)[k].Name, 1/4)`: `roleIdx` is a ghost declaration that could not be translated
- **[`translator_refusal`]** `examples/gno.land/p/nt/accesscontrol/v0:55` (`package`): in `invariant (forall k int :: {view(rs.Roles)[k]} 0 <= k && k < len(view(rs.Roles)) ==> view(rs.Roles)[k] != nil && roleIdx(rs, view(rs.Roles)[k]) == k && reads(view(rs.Roles)[k].Name, 1/4)) && (0 <= i_range && i_range < len(rs.Roles) ==> view(rs.Roles)[i_range] != nil)`: `roleIdx` is a ghost declaration that could not be translated
- **[`translator_refusal`]** `examples/gno.land/p/nt/accesscontrol/v0:95` (`package`): in `requires for each k, r in rs.Roles: r != nil && roleIdx(rs, r) == k && reads(r.Name, 1/4)`: `roleIdx` is a ghost declaration that could not be translated
- **[`translator_refusal`]** `examples/gno.land/p/nt/accesscontrol/v0:95` (`package`): in `ensures  for each k, r in rs.Roles: r != nil && roleIdx(rs, r) == k && reads(r.Name, 1/4)`: `roleIdx` is a ghost declaration that could not be translated
- **[`translator_refusal`]** `examples/gno.land/p/nt/accesscontrol/v0:95` (`package`): in `ensures  result2 == nil ==> result != nil && 0 <= roleIdx(rs, result) && roleIdx(rs, result) < len(rs.Roles) && view(rs.Roles)[roleIdx(rs, result)] == result`: `roleIdx` is a ghost declaration that could not be translated
- **[`translator_refusal`]** `examples/gno.land/p/nt/accesscontrol/v0:95` (`package`): in `invariant (forall k int :: {view(rs.Roles)[k]} 0 <= k && k < len(view(rs.Roles)) ==> view(rs.Roles)[k] != nil && roleIdx(rs, view(rs.Roles)[k]) == k && reads(view(rs.Roles)[k].Name, 1/4)) && (0 <= i_range && i_range < len(rs.Roles) ==> view(rs.Roles)[i_range] != nil)`: `roleIdx` is a ghost declaration that could not be translated
- **[`translator_refusal`]** `examples/gno.land/p/nt/accesscontrol/v0:108` (`package`): in `requires for each k, r in rs.Roles: r != nil && roleIdx(rs, r) == k && reads(r.Name, 1/2) && reads(r.Ownable, 1/2) && r.Ownable != nil && ownableIdx(rs, r.Ownable) == k && acc(Owned(r.Ownable), 1/2) && reads(r.Holders, 1/2) && r.Holders != nil && holderIdx(rs, r.Holders) == k && acc(SetTree(r.Holders))`: `roleIdx` is a ghost declaration that could not be translated
- **[`translator_refusal`]** `examples/gno.land/p/nt/accesscontrol/v0:145` (`package`): in `requires for each k, r in rs.Roles: r != nil && roleIdx(rs, r) == k && reads(r.Name, 1/2) && reads(r.Ownable, 1/2) && r.Ownable != nil && ownableIdx(rs, r.Ownable) == k && acc(Owned(r.Ownable), 1/2) && reads(r.Holders, 1/2) && r.Holders != nil && holderIdx(rs, r.Holders) == k && acc(SetTree(r.Holders))`: `roleIdx` is a ghost declaration that could not be translated
- **[`translator_refusal`]** `examples/gno.land/p/nt/accesscontrol/v0:188` (`package`): in `requires for each k, r in rs.Roles: r != nil && roleIdx(rs, r) == k && reads(r.Name, 1/2) && reads(r.Holders, 1/2) && r.Holders != nil && holderIdx(rs, r.Holders) == k && acc(SetTree(r.Holders))`: `roleIdx` is a ghost declaration that could not be translated
- **[`translator_refusal`]** `examples/gno.land/p/samcrew/tablesort/v0` (`package`): in ghost declaration `pure func rowIdx(t *Table, r []string) int`: pure func rowIdx takes heap-reaching parameter(s) r, t outside any required acc(...): in Viper a pure function without permission ignores in-place mutations; add `requires acc(Pred(r), wildcard)`
- **[`translator_refusal`]** `examples/gno.land/p/samcrew/tablesort/v0:20` (`package`): in `requires for each k, r in table.Rows: r != nil && rowIdx(table, r) == k && acc(RowSlice(r))`: `rowIdx` is a ghost declaration that could not be translated
- **[`translator_refusal`]** `examples/gno.land/p/samcrew/tablesort/v0:20` (`package`): in `invariant for each k, r in table.Rows: r != nil && rowIdx(table, r) == k && acc(RowSlice(r))`: `rowIdx` is a ghost declaration that could not be translated
- **[`strict_ai_violation`]** `examples/gno.land/r/nt/grc20reg/v0/grc20reg.gno` (`package`): assumed function body "Transfer" is disallowed under -strict-ai
  - *Fix hint:* Remove the assume marker so the function body is verified.
- **[`strict_ai_violation`]** `examples/gno.land/r/nt/grc20reg/v0/grc20reg.gno` (`package`): assumed function body "Approve" is disallowed under -strict-ai
  - *Fix hint:* Remove the assume marker so the function body is verified.
- **[`strict_ai_violation`]** `examples/gno.land/r/nt/grc20reg/v0/grc20reg.gno` (`package`): assumed function body "TransferFrom" is disallowed under -strict-ai
  - *Fix hint:* Remove the assume marker so the function body is verified.
- **[`translator_refusal`]** `examples/gno.land/r/nt/grc20reg/v0:120` (`package`): an opaque call may write through tmp8: a foreign object model *gno.land/p/nt/grc20/v0.Token: its fields belong to its package
- **[`translator_refusal`]** `examples/gno.land/r/nt/grc20reg/v0:120` (`package`): a call that may re-enter is unsupported in Transfer, which holds the tree registry of objects at half share: its caller would keep what the re-entry changed
- **[`translator_refusal`]** `examples/gno.land/r/nt/grc20reg/v0:127` (`package`): an opaque call may write through tmp12: a foreign object model *gno.land/p/nt/grc20/v0.Token: its fields belong to its package
- **[`translator_refusal`]** `examples/gno.land/r/nt/grc20reg/v0:127` (`package`): a call that may re-enter is unsupported in Approve, which holds the tree registry of objects at half share: its caller would keep what the re-entry changed
- **[`translator_refusal`]** `examples/gno.land/r/nt/grc20reg/v0:138` (`package`): an opaque call may write through tmp16: a foreign object model *gno.land/p/nt/grc20/v0.Token: its fields belong to its package
- **[`translator_refusal`]** `examples/gno.land/r/nt/grc20reg/v0:138` (`package`): a call that may re-enter is unsupported in TransferFrom, which holds the tree registry of objects at half share: its caller would keep what the re-entry changed
- **[`strict_ai_violation`]** `examples/gno.land/r/gnoland/coins/coins.gno` (`package`): assumed function body "renderBalances" is disallowed under -strict-ai
  - *Fix hint:* Remove the assume marker so the function body is verified.
- **[`translator_refusal`]** `examples/gno.land/r/gnoland/coins:161` (`package`): an opaque call inside a loop with a quantified invariant: this is unsupported
  - *Fix hint:* An opaque call inside a loop with slice/map permissions hits a Silicon snapshot limit (T254). Give the callee an explicit contract (or `//@ use` speclib module), or move the call outside the loop.
- **[`translator_refusal`]** `examples/gno.land/r/gnoland/coins:161` (`package`): an opaque call inside a loop with a quantified invariant: this is unsupported
  - *Fix hint:* An opaque call inside a loop with slice/map permissions hits a Silicon snapshot limit (T254). Give the callee an explicit contract (or `//@ use` speclib module), or move the call outside the loop.
- **[`translator_refusal`]** `examples/gno.land/r/gnoland/coins:161` (`package`): an opaque call inside a loop with a quantified invariant: this is unsupported
  - *Fix hint:* An opaque call inside a loop with slice/map permissions hits a Silicon snapshot limit (T254). Give the callee an explicit contract (or `//@ use` speclib module), or move the call outside the loop.
- **[`translator_refusal`]** `examples/gno.land/r/gnoland/coins:161` (`package`): an opaque call inside a loop with a quantified invariant: this is unsupported
  - *Fix hint:* An opaque call inside a loop with slice/map permissions hits a Silicon snapshot limit (T254). Give the callee an explicit contract (or `//@ use` speclib module), or move the call outside the loop.
- **[`translator_refusal`]** `examples/gno.land/r/gnoland/coins:161` (`package`): an opaque call inside a loop with a quantified invariant: this is unsupported
  - *Fix hint:* An opaque call inside a loop with slice/map permissions hits a Silicon snapshot limit (T254). Give the callee an explicit contract (or `//@ use` speclib module), or move the call outside the loop.
- **[`translator_refusal`]** `examples/gno.land/r/gnoland/coins:161` (`package`): an opaque call inside a loop with a quantified invariant: this is unsupported
  - *Fix hint:* An opaque call inside a loop with slice/map permissions hits a Silicon snapshot limit (T254). Give the callee an explicit contract (or `//@ use` speclib module), or move the call outside the loop.
- **[`translator_refusal`]** `examples/gno.land/r/gnoland/coins:161` (`package`): an opaque call inside a loop with a quantified invariant: this is unsupported
  - *Fix hint:* An opaque call inside a loop with slice/map permissions hits a Silicon snapshot limit (T254). Give the callee an explicit contract (or `//@ use` speclib module), or move the call outside the loop.
- **[`translator_refusal`]** `examples/gno.land/r/gnoland/coins:165` (`package`): an opaque call inside a loop with a quantified invariant: this is unsupported
  - *Fix hint:* An opaque call inside a loop with slice/map permissions hits a Silicon snapshot limit (T254). Give the callee an explicit contract (or `//@ use` speclib module), or move the call outside the loop.
- **[`translator_refusal`]** `examples/gno.land/r/gnoland/coins:165` (`package`): an opaque call inside a loop with a quantified invariant: this is unsupported
  - *Fix hint:* An opaque call inside a loop with slice/map permissions hits a Silicon snapshot limit (T254). Give the callee an explicit contract (or `//@ use` speclib module), or move the call outside the loop.
- **[`translator_refusal`]** `examples/gno.land/r/gnoland/coins:165` (`package`): an opaque call inside a loop with a quantified invariant: this is unsupported
  - *Fix hint:* An opaque call inside a loop with slice/map permissions hits a Silicon snapshot limit (T254). Give the callee an explicit contract (or `//@ use` speclib module), or move the call outside the loop.
- **[`translator_refusal`]** `examples/gno.land/r/gnoland/coins:165` (`package`): an opaque call inside a loop with a quantified invariant: this is unsupported
  - *Fix hint:* An opaque call inside a loop with slice/map permissions hits a Silicon snapshot limit (T254). Give the callee an explicit contract (or `//@ use` speclib module), or move the call outside the loop.
- **[`translator_refusal`]** `examples/gno.land/r/gnoland/coins:165` (`package`): an opaque call inside a loop with a quantified invariant: this is unsupported
  - *Fix hint:* An opaque call inside a loop with slice/map permissions hits a Silicon snapshot limit (T254). Give the callee an explicit contract (or `//@ use` speclib module), or move the call outside the loop.
- **[`translator_refusal`]** `examples/gno.land/r/gnoland/coins:165` (`package`): an opaque call inside a loop with a quantified invariant: this is unsupported
  - *Fix hint:* An opaque call inside a loop with slice/map permissions hits a Silicon snapshot limit (T254). Give the callee an explicit contract (or `//@ use` speclib module), or move the call outside the loop.
- **[`translator_refusal`]** `examples/gno.land/r/gnoland/coins:165` (`package`): an opaque call inside a loop with a quantified invariant: this is unsupported
  - *Fix hint:* An opaque call inside a loop with slice/map permissions hits a Silicon snapshot limit (T254). Give the callee an explicit contract (or `//@ use` speclib module), or move the call outside the loop.
