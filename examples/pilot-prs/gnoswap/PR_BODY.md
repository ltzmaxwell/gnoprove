> **ON HOLD, do not send:** `rbac/v1`, its only target, does not prove on the current code, and the kit pins `v0.6.2`, whose results are void. See [what proves today](../../gnoswap/README.md#what-proves-today).

# PR Title
ci: add advisory gnoprove formal verification pilot for `p/gnoswap/rbac/v1`

# PR Body

## Summary

Adds a minimal, **zero-edit**, **advisory-only** formal verification CI pilot for `contract/p/gnoswap/rbac/v1` using [`gnoprove`](https://github.com/ltzmaxwell/gnoprove) (`v0.6.2`).

- **Zero edits to `.gno` contracts:** all specifications live out-of-band in `specs/gnoprove/p_rbac_v1.spec.gno`.
- **Non-blocking & path-scoped:** `.github/workflows/gnoprove.yml` sets `continue-on-error: true` and runs **only** on PRs touching `contract/p/gnoswap/rbac/v1/**` or `specs/gnoprove/**` (plus manual `workflow_dispatch`), so unrelated PRs pay zero CI time.
- **Strict, self-contained core check:** verifies all **30/30 functions** under `-verify -vacuity -strict-ai` (no user `assume func` stubs, no raw Viper blocks, all 116 contracts probed satisfiable, all 32 bodies probed reachable; **29.1s cold / 762 MiB peak container RAM** on a standard GitHub `ubuntu-24.04` runner).
- **Supply-chain pinned:** downloads the tagged release tarball and verifies it against `SHA256SUMS.txt` before execution.

## Properties checked on `p/gnoswap/rbac/v1`

- **`Ownable2Step`:** `TransferOwnershipBy`, `AcceptOwnershipBy`, and `DropOwnershipBy` exact authorization, atomic promotion/clearing, and unchanged-on-error frame invariants.
- **`RBAC`:** `RegisterRole` uniqueness/binding, `UpdateRoleAddress` targeted update, `RemoveRole` **never removes reserved system roles**, ownable non-interference across all role mutations, and exact lookup agreement for `IsAuthorized`/`GetRoleAddress` (`GetAllRoleAddresses` currently proves non-nil map ownership and read framing only).

## Honest limits & trust boundary

- Standard `gnoprove` model assumptions apply (no gas/persistence modelling, partial correctness without `decreases`, GnoVM-tested `std/strings` premise, pinned Silicon/Z3 container digest): see [`docs/trust.md`](https://github.com/ltzmaxwell/gnoprove/blob/main/docs/trust.md) and [`SECURITY.md`](https://github.com/ltzmaxwell/gnoprove/blob/main/SECURITY.md).
- `GetAllRoleAddresses` is currently specified for non-nil map ownership and read framing only — not element-by-element equality with `rb.roles` (returning an empty map still verifies against this sidecar spec).
- Writing this formal spec previously surfaced a minor library-level edge case (`Ownable2Step.IsOwner(address(""))` returns `true` after `DropOwnershipBy`); the sidecar spec faithfully documents and matches the current code.

## Files added (3 files, zero code changes)

- `.github/workflows/gnoprove.yml`
- `specs/gnoprove/p_rbac_v1.spec.gno`
- `specs/gnoprove/README.md`

## Measured CI performance (standard `ubuntu-24.04` runner, cold `-no-cache`)

From [gnoprove CI benchmark run #49540861402](https://github.com/ltzmaxwell/gnoprove/actions/runs/49540861402) (4 vCPU, 15.3 GiB RAM, cold Silicon image pull `4.8s`):

```text
$ gnoprove -verify -vacuity -strict-ai -no-cache \
    -spec specs/gnoprove/p_rbac_v1.spec.gno contract/p/gnoswap/rbac/v1
no vacuity: all 116 contracts are satisfiable
no vacuity: all 32 bodies can be run to the end
verified 30 functions
-> 29.1s cold wall time, 762 MiB peak container RAM
```
