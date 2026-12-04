# Issue: Gno language spec §4.5 disagrees with GnoVM on realm borrowing semantics

**Target:** `gnolang/gno` (related: `gno-fixes` PR #108)
**Severity:** Low

---

### Summary
While formalizing Gno's realm-borrowing rules and cross-checking them against the live GnoVM, we found that Gno specification §4.5 does not match the GnoVM's actual `PushFrameCall` / receiver-borrow behavior (in particular, when `/p/` methods on realm-stamped receivers borrow the receiver's realm vs. when `GetFirstObject` returns `nil` on primitive-underlying or nil receivers).

### Suggested Fix
Update spec §4.5 to match the GnoVM's actual borrowing semantics (or the updated semantics once `#6495` lands) and link the spec section to the corresponding VM tests.

*(Noted while validating GnoVM semantics with [gnoprove](https://github.com/ltzmaxwell/gnoprove).)*
