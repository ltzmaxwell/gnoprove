# Issue: `p/nt/poa/v0`: `(*PoA).AddValidator` and `RemoveValidator` perform no caller authorization

**Target:** `gnolang/gno`
**Severity:** Low

---

### Summary
In `examples/gno.land/p/nt/poa/v0/poa.gno:39`, `(*PoA).AddValidator` and `RemoveValidator` perform no caller/owner check — authorization relies entirely on the embedding realm (such as `r/sys/validators/v2`). If a realm embeds or exposes `*PoA` without wrapping every mutator in a governance/owner check, any caller can modify the validator set.

### Suggested Fix
Document prominently in `p/nt/poa/v0` doc comments and `README.md` that `PoA` is an unauthenticated store whose mutators **must** be gated by the embedding realm (or require an explicit owner/auth check).

*(Noted while verifying `p/nt/poa/v0` with [gnoprove](https://github.com/ltzmaxwell/gnoprove).)*
