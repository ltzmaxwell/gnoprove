# Issue: `r/sys/users`: `(*UserData).UpdateName` and `Delete` trust whatever `*UserData` receiver is passed

**Target:** `gnolang/gno`
**Severity:** Medium

---

### Summary
In `examples/gno.land/r/sys/users/store.gno:232-281`, `(*UserData).UpdateName`, `UpdateNameIgnoreCanonical`, and `Delete` check that `rlm.Address()` is a whitelisted controller, but never verify that the receiver `u *UserData` is actually the canonical record stored in `addressStore` for `u.addr`. A controller passing a stale or freshly constructed `*UserData` can break the bijection between `nameStore` and `addressStore`.

### Minimal Showcase (`gnoprove`)
When checking the `nameStore` ↔ `addressStore` bijection invariant on `r/sys/users/store.gno`:
```sh
gnoprove -audit store.gno
```
the proof of `UpdateName` and `Delete` **fails** unless you add an extra precondition assuming `u` is already the stored record (`addressStore.Get(u.addr) == u`).

### Suggested Fix
Check `addressStore.Get(u.addr.String()) == u` inside `updateName` and `delete` and return an error if the receiver does not match the stored record.

*(Surfaced with [gnoprove](https://github.com/ltzmaxwell/gnoprove).)*
