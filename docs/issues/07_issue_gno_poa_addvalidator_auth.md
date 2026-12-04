# Issue: `p/nt/poa/v0`: `(*PoA).AddValidator` / `RemoveValidator` perform no caller authorization (undocumented footgun)

**Target:** `gnolang/gno`
**Severity:** Low

---

### Summary
In `examples/gno.land/p/nt/poa/v0/poa.gno:39`, `(*PoA).AddValidator` (and `RemoveValidator`) perform no caller/owner check at all — they rely entirely on the embedding realm (like `r/sys/validators/v2`) to gate calls on GovDAO. If a realm exposes a `*PoA` or forgets an authorization wrapper, anyone can add arbitrary validators.

### How `gnoprove` surfaced it
While generating `access-poa.json`, `gnoprove` verified the validator-power return contract but surfaced that `PoA` carries no ownership/caller invariant of its own (`docs/details.md:676`).

### Suggested Fix
Document prominently in `p/nt/poa/v0` doc comments and `README.md` that `PoA` is an unauthenticated data structure whose mutators **must** be gated by the embedding realm (or optionally embed `ownable.Ownable` / require an explicit auth callback).
