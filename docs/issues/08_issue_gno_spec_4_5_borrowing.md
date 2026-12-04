# Issue: Gno language spec §4.5 disagrees with GnoVM on realm borrowing semantics

**Target:** `gnolang/gno` (related: `gno-fixes` PR #108)
**Severity:** Low

---

### Summary
While formalizing Gno's realm-borrowing model in [`gnoprove`](https://github.com/ltzmaxwell/gnoprove) and testing it against the live GnoVM (`oracle/realms/`), we found that Gno specification §4.5's description of borrowing does not match the GnoVM's actual `PushFrameCall` / receiver-borrow behavior (specifically around when `/p/` methods on realm-stamped receivers borrow the receiver's realm vs. when `GetFirstObject` returns `nil` on primitive/nil receivers).

### Suggested Fix
Align spec §4.5 with the GnoVM's actual borrowing rules (or with the updated rules once `#6495` lands) and link the spec section to the corresponding VM tests.
