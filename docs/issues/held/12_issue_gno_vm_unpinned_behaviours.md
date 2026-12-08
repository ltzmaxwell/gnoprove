# Issue: Add GnoVM regression tests pinning two untested VM semantics relied on by realms

**Target:** `gnolang/gno`
**Severity:** Unrated (not ready)
**Check:** Checked 2026-12-04 against gnolang/gno master 4c8ca191a. The draft never says which two behaviours; nothing to file yet.

---

### Summary
While checking realm-verification assumptions against the live GnoVM, we found two VM behaviors that realm contracts rely on but that currently have no dedicated VM regression test in `gnolang/gno`. Adding minimal `gno test` cases in `gnovm/tests/files/` will ensure future VM changes cannot silently alter these behaviors without failing CI.

*(Noted while validating GnoVM semantics with [gnoprove](https://github.com/ltzmaxwell/gnoprove).)*
