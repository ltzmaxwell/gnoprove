# Issue: `p/nt/accesscontrol/v0`: all `Role` and `Roles` struct fields are exported, breaking encapsulation

**Target:** `gnolang/gno` (related: `gno-fixes` PR #264, closed)
**Severity:** Medium

---

### Summary
In `examples/gno.land/p/nt/accesscontrol/v0/accesscontrol.gno:19-30`, every internal field of `Role` and `Roles` is exported:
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
Any caller holding a `*Role` (e.g. returned from `FindRole`) or `*Roles` can directly mutate `Holders`, `Ownable`, `Roles`, or `UserToRoles`, bypassing admin checks and desynchronizing `Role.Holders` from `Roles.UserToRoles`.

### How `gnoprove` surfaced it
When verifying `p/nt/accesscontrol/v0` (`access-accesscontrol.json`), `gnoprove` could not state or enforce a sound `GrantRole`/`RevokeRole` or `Holders`↔`UserToRoles` consistency invariant because the exported fields allow direct external mutation outside the package's methods.

### Suggested Fix
Unexport `Holders`, `Ownable`, `Roles`, and `UserToRoles` (exposing read-only getters where needed) so all role-membership mutations flow through the admin-checked methods.
