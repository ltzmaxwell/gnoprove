# Issue: `r/sys/users`: `UpdateName` / `Delete` act on any `*UserData`, including one that is not in the store

**Target:** `gnolang/gno`
**Severity:** Low (only a whitelisted controller realm can trigger it)
**Checked:** 2026-12-04, live result below reproduced on master `4c8ca191a`.

---

### Summary
`(*UserData).UpdateName`, `UpdateNameIgnoreCanonical` and `Delete` (`examples/gno.land/r/sys/users/store.gno`) check that the caller is a whitelisted controller and that the receiver is not deleted, but never check that the receiver is the record stored for `u.addr`.

A controller can pass `new(users.UserData)` (all fields zero; allowed from another package). `UpdateName` then writes the new name into `nameStore` pointing at a record whose address is empty, so the name is taken and resolves to nobody.

On master, in-package (`updateName` is what `UpdateName` calls after the controller check):
```go
u := &UserData{}
err := u.updateName("squat123", false)
d, _ := ResolveName("squat123")
// err == nil, d != nil, d.Addr() == "", nameStore.Has("squat123") == true
```

Controllers are trusted, so this is a defence-in-depth gap rather than an open exploit: a buggy controller can permanently take names, and the same unchecked receiver lets it act on a stale record.

### Suggested fix
In `updateName` and `delete`, return an error unless `addressStore.Get(u.addr.String())` is `u` (or at least unless `u.addr` is valid).
