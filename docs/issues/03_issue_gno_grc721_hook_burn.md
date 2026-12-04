# Issue: `p/nt/grc721/v0`: `Extension.OnTransfer` hook can burn or re-transfer the token during `TransferFrom`

**Target:** `gnolang/gno`
**Severity:** Medium

---

### Summary
In `examples/gno.land/p/nt/grc721/v0/token.gno:333`, `TransferFrom` invokes the registered extension hook `ext.OnTransfer(from, to, tid)` **before** emitting `TransferEvent` and returning `nil`. Because `ext.OnTransfer` runs with arbitrary extension code (and no reentrancy lock on the ledger), a hook can call `Burn(tid)` or re-transfer `tid` right after the transfer, leaving `OwnerOf(tid)` empty/changed immediately after `TransferFrom` succeeds.

### How `gnoprove` surfaced it
When formally verifying `p/nt/grc721/v0` (`grc721-ledger.json`, 15/15 functions), `gnoprove` flagged `ext.OnTransfer`, `ext.OnMint`, and `ext.OnBurn` as **RE-ENTERED** dynamic calls: the postcondition *"after `TransferFrom`, `to` owns `tid`"* only verifies when no extension hook is registered (or when hooks are prevented from re-entering `Burn`/`TransferFrom`). A live GnoVM test confirms `OwnerOf(tid)` is empty after `TransferFrom` when `OnTransfer` burns `tid`.

### Suggested Fix
Either:
- Add a reentrancy guard around `TransferFrom`/`Mint`/`Burn` while invoking `ext.On*` hooks, or
- Document explicitly that `TransferFrom` postconditions (and `TransferEvent` ordering) do not hold if an extension mutates ledger state inside `OnTransfer`, and emit `TransferEvent` before invoking `ext.OnTransfer`.
