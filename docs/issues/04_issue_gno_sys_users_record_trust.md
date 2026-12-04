# Issue: `r/sys/users`: `(*UserData).UpdateName` and `Delete` trust whatever `*UserData` receiver is passed

**Target:** `gnolang/gno`
**Severity:** Medium

---

### Summary
In `examples/gno.land/r/sys/users/store.gno:232-281`, `(*UserData).UpdateName`, `UpdateNameIgnoreCanonical`, and `Delete` validate that `rlm.Address()` is a whitelisted controller, but never check that the receiver `u *UserData` is actually the canonical record stored in `addressStore` / `nameStore` for `u.addr`. A whitelisted controller passing a freshly constructed or stale `*UserData` pointer can corrupt the bijection between `nameStore` and `addressStore`.

### How `gnoprove` surfaced it
While formally verifying `r/sys/users/store.gno` (`users-store.json`, 39/39 functions), `gnoprove` could only prove the core bijection invariant (`nameStore` ↔ `addressStore`) by adding an explicit precondition assuming the receiver `u` is a record `r/sys/users` itself handed out (`docs/details.md:687`). Without that extra assumption, Silicon rejects the proof because an arbitrary `*UserData` breaks the store invariant.

### Suggested Fix
Verify in `updateName` / `delete` that `addressStore.Get(u.addr.String()) == u` (rejecting any forged or stale `*UserData` receiver with an error), eliminating the implicit trust assumption on controllers.
