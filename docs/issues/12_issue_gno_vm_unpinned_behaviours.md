# Issue: Add VM regression tests pinning two untested GnoVM semantics relied on by realms and verifiers

**Target:** `gnolang/gno`
**Severity:** Info

---

### Summary
While validating [`gnoprove`](https://github.com/ltzmaxwell/gnoprove)'s semantics against the live GnoVM (`check-premises.sh`, `oracle/`), we noted two VM behaviors that realm proofs and contracts rely on but that currently have no dedicated VM regression test pinning them in `gnolang/gno` (currently only pinned by `gnoprove`'s external `oracle/` suite).

### Suggested Fix
Port the corresponding minimal `gno test` cases into `gnovm/tests/files/` so future GnoVM changes cannot silently alter these semantics without failing CI.
