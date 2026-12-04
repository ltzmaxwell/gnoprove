# Local Issue & PR Showcase Queue (`gnoprove`)

Every item from our triage table filed locally as a ready-to-paste GitHub issue or PR comment, each paired with a concrete `gnoprove -audit` verification snippet (Before counterexample → After verified fix, or live GnoVM oracle repro) where applicable.

| # | Severity | Summary | Target | Status | Draft File |
|---:|---|---|---|---|---|
| 1 & 2 | **high** | Realm handout mutation (`handout_twotx.txtar`) & stored-callback `cur` spoofing (`curcall`) | Comment on `gnolang/gno#6495` | Ready to post | [01_comment_gno_pr6495_handout_and_curcall.md](01_comment_gno_pr6495_handout_and_curcall.md) |
| L1–L5 | **high** | 5 known-open "launder" loophole tests (`e`/`h`/`i`/`k`/`l`) | `gnolang/gno` (tracking issue) | Ready to post | [02_issue_gno_launder_loopholes_L1_L5.md](02_issue_gno_launder_loopholes_L1_L5.md) |
| E1 | medium | `disperse`: any user can take the realm's whole balance | **Skip** — duplicate of `gno-fixes` PR #389 | Skipped (review #389) | — |
| 4 | **medium** | `grc721`: extension hook `OnTransfer` can burn token right after transfer | `gnolang/gno` | Ready to post | [03_issue_gno_grc721_hook_burn.md](03_issue_gno_grc721_hook_burn.md) |
| 5 | **medium** | `r/sys/users`: `UpdateName`/`Delete` trust whatever `*UserData` receiver they're given | `gnolang/gno` | Ready to post | [04_issue_gno_sys_users_record_trust.md](04_issue_gno_sys_users_record_trust.md) |
| 6 | **medium** | `p/nt/accesscontrol`: every `Role`/`Roles` field is exported | `gnolang/gno` (related: `gno-fixes` PR #264) | Ready to post | [05_issue_gno_accesscontrol_exported_fields.md](05_issue_gno_accesscontrol_exported_fields.md) |
| 3 | **low** | `soliditypatterns/banker`: `Deposit` sum `currentBalance + amount` can wrap `int64` | `gnolang/gno` | Ready to post | [06_issue_gno_soliditypatterns_banker_overflow.md](06_issue_gno_soliditypatterns_banker_overflow.md) |
| 7 | **low** | `p/nt/poa`: `AddValidator` checks no caller | `gnolang/gno` | Ready to post | [07_issue_gno_poa_addvalidator_auth.md](07_issue_gno_poa_addvalidator_auth.md) |
| 9 | **low** | Spec §4.5 disagrees with VM on borrowing | `gnolang/gno` (related: `gno-fixes` PR #108) | Ready to post | [08_issue_gno_spec_4_5_borrowing.md](08_issue_gno_spec_4_5_borrowing.md) |
| E2 | **low** | `r/demo/disperse`: `splitString("100")` gives `("", "100")`; `Atoi` errors become `0` | `gnolang/gno` | Ready to post (Before+After verified) | [09_issue_gno_disperse_splitstring_atoi.md](09_issue_gno_disperse_splitstring_atoi.md) |
| E3 | **low** | `r/demo/defi/atomicswap`: `Status()` never returns `"expired"`; `Claim` ignores deadline | `gnolang/gno` | Ready to post (Before+After verified) | [10_issue_gno_atomicswap_expired_status.md](10_issue_gno_atomicswap_expired_status.md) |
| E5 | **low** | GnoSwap `SafeMulDivInt64` returns `0` when `c == 0` instead of panicking | `gnoswap-labs/gnoswap` | Ready to post (Before+After verified) | [11_issue_gnoswap_safemuldiv_divzero.md](11_issue_gnoswap_safemuldiv_divzero.md) |
| 10 | **info** | Two VM behaviours have no test pinning them | `gnolang/gno` | Ready to post | [12_issue_gno_vm_unpinned_behaviours.md](12_issue_gno_vm_unpinned_behaviours.md) |
| F1 & 8 | **info** | `foo20` exported `Ownable`/`Token` (showcase only) & `namereg` GovDAO rename (docs only) | Showcase / docs only | Local note | [13_showcase_foo20_and_namereg_docs.md](13_showcase_foo20_and_namereg_docs.md) |
| 14 | **high** | `p/onbloc/int256/v0`: `Int.Int64()` `BitLen() > 64` guard silently flips signs instead of panicking | `gnolang/gno` | Ready to post (Before+After verified) | [14_issue_gno_int256_int64_sign_flip.md](14_issue_gno_int256_int64_sign_flip.md) |
| 15 | **medium** | `p/nt/checkpoint/v0`: exported `History.Add(height, delta)` wraps `int64` on overflow | `gnolang/gno` | Ready to post (Before+After verified) | [15_issue_gno_checkpoint_history_add_overflow.md](15_issue_gno_checkpoint_history_add_overflow.md) |
| 16 | **low** | `p/nt/avl/pager/v0` & `p/nt/bptree/pager/v0`: empty tree page 1 returns `HasPrev == true` | `gnolang/gno` | Ready to post (Before+After verified) | [16_issue_gno_pager_empty_tree_hasprev.md](16_issue_gno_pager_empty_tree_hasprev.md) |
| 17 | **low** | `p/moul/fifo/v0`: `New(maxSize)` doesn't clamp negative `maxSize`; `Append`/`Prepend` bypass `maxSize == 0` | `gnolang/gno` | Ready to post (Before+After verified) | [17_issue_gno_fifo_negative_maxsize.md](17_issue_gno_fifo_negative_maxsize.md) |
| 18 | **info** | `r/demo/counter`: `Increment()` performs unchecked `counter++` (`int64` overflow) | `gnolang/gno` | Ready to post (Before+After verified) | [18_issue_gno_counter_increment_overflow.md](18_issue_gno_counter_increment_overflow.md) |
| E4 | none | GnoSwap `emission` callback order | **Dropped** (code is correct) | Dropped | — |
