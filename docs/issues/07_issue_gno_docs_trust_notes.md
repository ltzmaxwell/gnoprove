# Issue: docs: two library trust assumptions that are not written down (`p/nt/poa/v0`, `p/nt/grc721/v0`)

**Target:** `gnolang/gno`
**Severity:** Info (docs only)
**Checked:** 2026-12-04 against master `4c8ca191a`.

---

### Summary
Two libraries are correct as written but rely on their caller in ways the docs do not say.

1. **`p/nt/poa/v0`: mutators check no caller.** `(*PoA).AddValidator` (`poa.gno:39`) and `RemoveValidator` (`poa.gno:63`) only check set membership and power. The doc comment (`poa.gno:12-19`) lists those rules but not that the embedding realm must gate every call. The one in-tree user, `r/sys/validators/v2`, does gate them; a new realm that exposes its `*PoA` would let anyone change the validator set.
2. **`p/nt/grc721/v0`: hooks may change ownership mid-transfer.** `types.gno:36-46` already documents extension hooks as an issuer trust grant (veto, gas). It does not say that a hook runs after the ledger write and may call back into the ledger (for example `Burn(tid)`), so `OwnerOf(tid) == to` is not guaranteed after `TransferFrom` returns `nil`.

### Suggested fix
- `poa.gno`: add to the `PoA` doc comment: "PoA does no authorization; the embedding realm must gate `AddValidator` and `RemoveValidator`."
- `types.gno`: add to the `Extension` doc comment: "A hook may call back into the ledger, so ownership after a mint/transfer/burn is only what the hooks leave."
