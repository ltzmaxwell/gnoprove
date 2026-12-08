# Issue: `p/nt/grc721/v0`: `Extension.OnTransfer` hook can burn or re-transfer the token during `TransferFrom`

**Target:** `gnolang/gno`
**Severity:** Info (do not file as bug)
**Check:** Checked 2026-12-04 against gnolang/gno master 4c8ca191a. Works as written, but by design: only the issuer can register an extension (types.gno:36-46 documents hooks as an issuer trust grant), and the issuer can already burn. At most a doc line saying hooks may re-enter the ledger.

---

### Summary
In `examples/gno.land/p/nt/grc721/v0/token.gno:333`, `TransferFrom` invokes the registered extension hook `ext.OnTransfer(from, to, tid)` **before** emitting `TransferEvent` and returning `nil`. Because there is no reentrancy lock on the ledger, an extension's `OnTransfer` hook can call `Burn(tid)` (or re-transfer `tid`) during `TransferFrom`, leaving `OwnerOf(tid)` empty right after `TransferFrom` succeeds.

### Minimal Showcase (`gnoprove`)
Annotating `TransferFrom` with the expected postcondition (`OwnerOf(tid) == to` on `err == nil`) and running:
```sh
gnoprove -audit ledger.gno
```
flags `ext.OnTransfer` as a **RE-ENTERED** dynamic call: the postcondition fails unless no extension hook is registered or `TransferFrom` is guarded against re-entry (`//@ noreentry`). A live GnoVM test with a hook that calls `Burn(tid)` confirms `OwnerOf(tid)` is empty immediately after `TransferFrom` returns `nil`.

### Suggested Fix
Guard `TransferFrom`/`Mint`/`Burn` against re-entry during `ext.On*` callbacks (or emit `TransferEvent` before calling `ext.OnTransfer` and document that post-transfer ownership is not guaranteed if an extension mutates state).

*(Surfaced with [gnoprove](https://github.com/ltzmaxwell/gnoprove).)*
