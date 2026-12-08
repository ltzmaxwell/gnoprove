# Issue: `p/thox/accesscontrol` (quarantined): all `Role` and `Roles` struct fields are exported, breaking encapsulation

**Target:** `gnolang/gno` (related: `gno-fixes` PR #264, closed)
**Severity:** Info (do not file)
**Check:** Checked 2026-12-04 against gnolang/gno master 4c8ca191a. Path is wrong: the code is `examples/quarantined/gno.land/p/thox/accesscontrol` (quarantined, not deployed). gno-fixes #264 on the same point was closed "Not in scope".

---

### Summary
In `examples/quarantined/gno.land/p/thox/accesscontrol/accesscontrol.gno:19-30`, every internal field of `Role` and `Roles` is exported:
```go
type Role struct {
	Name    string
	Holders *avl.Tree // address -> struct{}
	Ownable *ownable.Ownable
}

type Roles struct {
	Roles       []*Role
	UserToRoles avl.Tree // address -> []*Role
	Ownable     *ownable.Ownable
}
```
Any caller holding a `*Role` (e.g., returned from `FindRole`) or `*Roles` can mutate `Holders`, `Ownable`, `Roles`, or `UserToRoles` directly, bypassing admin checks and desynchronizing `Role.Holders` from `Roles.UserToRoles`.

### Minimal Showcase (`gnoprove`)
Because `Holders`, `Ownable`, `Roles`, and `UserToRoles` are exported, no realm or package invariant over role membership can be enforced across calls — `gnoprove -audit` refuses any invariant over escaped mutable fields.

### Suggested Fix
Unexport `Holders`, `Ownable`, `Roles`, and `UserToRoles` and expose read-only getters where needed so all mutations flow through admin-checked methods.

*(Surfaced with [gnoprove](https://github.com/ltzmaxwell/gnoprove).)*
