> **ON HOLD, do not send:** none of its 4 targets prove on the current code, and the kit pins `v0.6.2`, whose results are void. See [what proves today](../../aib-ibc/README.md#what-proves-today).

# PR Title
ci: add advisory gnoprove formal verification pilot for IBC authority, packet keys, admin & ibcgov

# PR Body

## Summary

Adds a minimal, **zero-edit**, **advisory-only** formal verification CI pilot covering 4 core IBC v2 & governance targets using [`gnoprove`](https://github.com/ltzmaxwell/gnoprove) (`v0.6.2`):

- **Zero edits to `.gno` contracts:** all sidecar contracts live under `specs/gnoprove/`.
- **Non-blocking & path-scoped:** `.github/workflows/gnoprove.yml` sets `continue-on-error: true` and runs **only** on PRs touching the 4 verified paths or `specs/gnoprove/**` (plus `workflow_dispatch`).
- **Unfiltered core verification:** runs `gnoprove -verify -vacuity` (no `-func` filters, no `-partial`, every contract and body vacuity-probed) over **45 source functions / 47 Viper methods**:
  1. `gno.land/p/aib/authority/v0` (7/7)
  2. `gno.land/p/aib/ibc/host/v0/packet_key.gno` (6/6)
  3. `gno.land/r/aib/ibc/core/admin.gno` (23/23)
  4. `gno.land/r/aib/ibc/ibcgov/ibcgov.gno` (9/9)
- **Supply-chain pinned:** downloads `gnoprove v0.6.2`, verifies `SHA256SUMS.txt`, and pins the Silicon Docker digest and Z3 5.3.3.

## Honest scope & assumptions

- Sibling/dependency helpers are modelled in `specs/gnoprove/speclib/aib/` (7 small `.spec` files), reported explicitly on every run's `PREMISES` line and vacuity-probed for satisfiability.
- Explicit non-claims are documented in `specs/gnoprove/README.md` (e.g., `RetireClient`/`AddRelayer`/relayer-whitelist effects and `Authority.Assert`'s `IsCurrent()` guard are framing/gating-only today, not full effect proofs).
- Full TCB statement and wrong-proof policy: [`docs/trust.md`](https://github.com/ltzmaxwell/gnoprove/blob/main/docs/trust.md), [`SECURITY.md`](https://github.com/ltzmaxwell/gnoprove/blob/main/SECURITY.md).

## Files added (zero contract edits)

- `.github/workflows/gnoprove.yml`
- `specs/gnoprove/{p_authority_v0,p_ibc_host_packet_key,r_core_admin,r_ibcgov_core}.spec.gno`
- `specs/gnoprove/speclib/aib/*.spec` (7 minimal dependency specs)
- `specs/gnoprove/README.md`

## Measured CI & local verification (cold `-no-cache`, Z3 5.3.3)

On a standard GitHub `ubuntu-24.04` runner ([run #49540861402](https://github.com/ltzmaxwell/gnoprove/actions/runs/49540861402), 4 vCPU, 15.3 GiB RAM, cold Silicon image pull `4.8s`):
- `p/aib/authority/v0`: **`verified 8 functions`** — **17.2s** cold, **455 MiB** peak container RAM
- `r/aib/ibc/core/admin.gno`: **`verified 24 functions`** — **26.1s** cold, **677 MiB** peak container RAM

All 4 targets verified end-to-end on GitHub `ubuntu-24.04` with `gnoprove v0.6.2` ([fork run #49548204210](https://github.com/ltzmaxwell/gno-realms/actions/runs/49548204210), 2m 03s total job time):
```text
p_authority_v0.spec.gno        -> verified  8 functions ( 44 contracts, 10 bodies)
p_ibc_host_packet_key.spec.gno -> verified  6 functions ( 61 contracts,  8 bodies)
r_core_admin.spec.gno          -> verified 24 functions (151 contracts, 26 bodies)
r_ibcgov_core.spec.gno         -> verified  9 functions (156 contracts, 11 bodies)
```
