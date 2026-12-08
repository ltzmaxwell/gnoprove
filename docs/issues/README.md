# Issue drafts (`gnoprove`)

Checked 2026-12-04 against gnolang/gno master `4c8ca191a`: every claim below was reproduced live (`gno test`) and/or by `gnoprove`. Nothing here has been posted.

## Ready

| # | Severity | Finding | Target | Draft |
|---:|---|---|---|---|
| 01 | High | A handed-out `/p/` object is written later with the owner realm's authority, and a stored closure passes `Previous() == V` (live repros) | Comment on own PR `gnolang/gno#6495` | [01](01_comment_gno_pr6495_handout_and_curcall.md) |
| 14 | Medium | `p/onbloc/int256/v0`: `Int64()` returns a wrong-sign value for magnitudes in [2^63, 2^64) | `gnolang/gno` | [14](14_issue_gno_int256_int64_sign_flip.md) |
| 04 | Low | `r/sys/users`: `UpdateName`/`Delete` act on a `*UserData` that is not in the store | `gnolang/gno` | [04](04_issue_gno_sys_users_record_trust.md) |
| 09 | Low | `r/demo/disperse`: all-digit split is wrong; bad amounts become `0` | `gnolang/gno` (or fold into `gno-fixes` #389) | [09](09_issue_gno_disperse_splitstring_atoi.md) |
| 10 | Low | `r/demo/defi/atomicswap`: `Status()` never returns `"expired"`; `Claim` vs doc | `gnolang/gno` | [10](10_issue_gno_atomicswap_expired_status.md) |
| 19 | Low | `r/gnoland/boards2/v0`: huge `hours` wraps a ban into the past; `IsBanned` ignores expiry | `gnolang/gno` | [19](19_issue_gno_boards2_ban_overflow_and_expiry.md) |
| 07 | Info | Docs: `PoA` does no authorization; `grc721` hooks may change ownership mid-transfer | `gnolang/gno` | [07](07_issue_gno_docs_trust_notes.md) |
| 11 | Info | `gnsmath/v1`: `SafeMulDivInt64(0, b, 0)` returns `0` despite the doc | `gnoswap-labs/gnoswap` | [11](11_issue_gnoswap_safemuldiv_divzero.md) |
| 16 | Info | `avl`/`bptree` pager: empty tree page 1 has `HasPrev == true` | `gnolang/gno` | [16](16_issue_gno_pager_empty_tree_hasprev.md) |
| 17 | Info | `p/moul/fifo/v0`: `New(-5)` list holds one item | `gnolang/gno` | [17](17_issue_gno_fifo_negative_maxsize.md) |

## Held (not to file)

| # | Reason |
|---:|---|
| [02](held/02_issue_gno_launder_loopholes_L1_L5.md) | Already pinned in master tests; closed by #6495 |
| [03](held/03_issue_gno_grc721_hook_burn.md) | Issuer trust grant, documented in `types.gno`; the missing doc line moved to 07 |
| [05](held/05_issue_gno_accesscontrol_exported_fields.md) | Quarantined `p/thox`; `gno-fixes` #264 closed "not in scope" |
| [06](held/06_issue_gno_soliditypatterns_banker_overflow.md) | Unreachable, quarantined |
| [08](held/08_issue_gno_spec_4_5_borrowing.md) | No concrete spec/VM mismatch named |
| [12](held/12_issue_gno_vm_unpinned_behaviours.md) | Behaviours never named |
| [13](held/13_showcase_foo20_and_namereg_docs.md) | Local showcase; namereg GovDAO rename is already documented in `admin.gno` |
| [15](held/15_issue_gno_checkpoint_history_add_overflow.md) | Package exists only in local branch `my-apps` |
| [18](held/18_issue_gno_counter_increment_overflow.md) | Unreachable |

Not drafted: disperse balance drain (duplicate of `gno-fixes` #389); GnoSwap emission order (code is correct).
