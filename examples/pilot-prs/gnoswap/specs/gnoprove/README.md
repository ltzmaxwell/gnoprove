> **ON HOLD, do not send:** `rbac/v1`, its only target, does not prove on the current code, and the kit pins `v0.6.2`, whose results are void. See [what proves today](../../../../gnoswap/README.md#what-proves-today).

# gnoprove Formal Verification Pilot (`p/gnoswap/rbac/v1`)

Advisory formal-verification pilot using [gnoprove](https://github.com/ltzmaxwell/gnoprove)
with **zero edits** to production `.gno` source files.

## What is proved

[`p_rbac_v1.spec.gno`](p_rbac_v1.spec.gno) checks all **30/30 functions** of
`contract/p/gnoswap/rbac/v1` with `-verify -vacuity -strict-ai` (no user-supplied
`assume func` axioms, no raw Viper blocks, and every contract + body probed for
contradiction/unreachability):

- **`Ownable2Step` state machine:**
  - `TransferOwnershipBy` never alters `owner`, succeeds iff caller is `owner` and `newOwner` is non-empty and valid, sets `pendingOwner` on success, and leaves `pendingOwner` unchanged on failure.
  - `AcceptOwnershipBy` succeeds iff a `pendingOwner` exists and caller is `pendingOwner`, atomically promotes `pendingOwner` to `owner` and clears `pendingOwner`, and leaves both unchanged on failure.
  - `DropOwnershipBy` succeeds iff caller is `owner`, clears both `owner` and `pendingOwner` on success, and leaves both unchanged on failure.
- **`RBAC` role management:**
  - `RegisterRole` rejects empty/whitespace names and duplicates, binds the trimmed name to `addr`, preserves every other role, and never modifies ownable state.
  - `UpdateRoleAddress` rejects empty names, missing roles, and empty/invalid addresses, updates only the target role, and never modifies ownable state.
  - `RemoveRole` **never removes a reserved system role** (`admin`, `devops`, `community_pool`, `governance`, `gov_staker`, `xgns`, `pool`, `position`, `router`, `staker`, `emission`, `launchpad`, `protocol_fee`), deletes non-system roles on success, and never modifies ownable state.
  - `IsAuthorized` and `GetRoleAddress` agree exactly with the stored role map; `GetAllRoleAddresses` currently proves non-nil map ownership and read framing only.

## What is NOT proved (trust boundary)

- Standard `gnoprove` TCB limits apply (gas, persistence, termination without `decreases`, shipped stdlib `std/strings` premise tested on GnoVM, Viper/Silicon + Z3, pinned Docker image digest). See gnoprove's [Trust Statement](https://github.com/ltzmaxwell/gnoprove/blob/main/docs/trust.md) and [Security Policy](https://github.com/ltzmaxwell/gnoprove/blob/main/SECURITY.md).
- `GetAllRoleAddresses` proves non-nil map ownership and read framing only — not element-by-element map equality with `rb.roles` (returning an empty map still verifies).
- `Ownable2Step.IsOwner(address(""))` returns `true` after `DropOwnershipBy` (since `owner` is cleared to `""`); this spec matches the current implementation rather than forbidding zero-address callers.

## Run locally

Requires Docker and a local `gno` checkout (`GNOROOT`):

```sh
GNOROOT=/path/to/gno gnoprove -verify -vacuity -strict-ai \
  -spec specs/gnoprove/p_rbac_v1.spec.gno \
  contract/p/gnoswap/rbac/v1
```

## Removing or updating the pilot

- CI runs **advisory-only** (`continue-on-error: true`) and triggers only on PRs touching `contract/p/gnoswap/rbac/v1/**` or `specs/gnoprove/**`.
- Reverting this single PR removes all 3 files with zero impact on contracts or existing tests.
