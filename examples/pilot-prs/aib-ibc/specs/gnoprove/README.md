> **ON HOLD, do not send:** none of its 4 targets prove on the current code, and the kit pins `v0.6.2`, whose results are void. See [what proves today](../../../../aib-ibc/README.md#what-proves-today).

# gnoprove Formal Verification Pilot (AIB IBC v2 & Governance)

Advisory formal-verification pilot using [gnoprove](https://github.com/ltzmaxwell/gnoprove) (`v0.6.2`)
with **zero edits** to production `.gno` source files.

## What is proved (4 unfiltered targets, 45 source functions / 47 Viper methods)

Every target runs `-verify -vacuity` (full package/file, no `-func` filtering, no `-partial`, every contract and body probed for vacuity):

| Target | Spec | Functions | Key properties checked |
| --- | --- | ---: | --- |
| `gno.land/p/aib/authority/v0` | [`p_authority_v0.spec.gno`](p_authority_v0.spec.gno) | 7/7 (8 Viper) | `Authority` add/remove/has membership, last-member non-emptiness guard, `Assert` returns only when caller is in the authority set |
| `gno.land/p/aib/ibc/host/v0/packet_key.gno` | [`p_ibc_host_packet_key.spec.gno`](p_ibc_host_packet_key.spec.gno) | 6/6 | Big-endian packet commitment, receipt, and acknowledgement key prefix/length shape |
| `gno.land/r/aib/ibc/core/admin.gno` | [`r_core_admin.spec.gno`](r_core_admin.spec.gno) | 23/23 (24 Viper) | `assertGovernance` / `assertNotPaused` gating across governance admin entrypoints (`Pause`, `Unpause`, `AddGovernance`, `RemoveGovernance`, `FreezeClient`, `UnfreezeClient`, etc.) and `IsPaused` exact state |
| `gno.land/r/aib/ibc/ibcgov/ibcgov.gno` | [`r_ibcgov_core.spec.gno`](r_ibcgov_core.spec.gno) | 9/9 | `ibcgov` proposal/governance helper invariants and framing |

## What is assumed & NOT proved (honest limits)

- **Assumed dependency contracts (`speclib/aib/`):** These 4 targets use 7 local specification modules under `speclib/aib/` to model external/sibling helpers (listed explicitly on every run's `PREMISES` line and probed for satisfiability by `-vacuity`). Because they rely on user-supplied `assume func` stubs, they do not run under `-strict-ai`.
- **Explicit non-claims:**
  - `Authority.Assert` checks membership of `caller`; `rlm.IsCurrent()` is not yet constrained in the postcondition.
  - In `r/aib/ibc/core/admin.gno`, `RetireClient`, `AddRelayer`, and `ensureAuthorizedRelayer` prove governance gating and framing, not full client-retirement or relayer-whitelist state effects.
  - Standard `gnoprove` TCB limits apply (gas, persistence, termination without `decreases`, Viper/Silicon + Z3, pinned Docker digest): see gnoprove's [Trust Statement](https://github.com/ltzmaxwell/gnoprove/blob/main/docs/trust.md) and [Security Policy](https://github.com/ltzmaxwell/gnoprove/blob/main/SECURITY.md).

## Run locally

Requires Docker and a local `gno` checkout (`GNOROOT`):

```sh
GNOROOT=/path/to/gno gnoprove -speclib specs/gnoprove/speclib -verify -vacuity \
  -spec specs/gnoprove/p_authority_v0.spec.gno \
  gno.land/p/aib/authority/v0
```

## Removing or updating the pilot

- CI runs **advisory-only** (`continue-on-error: true`) and triggers only on PRs touching the 4 verified paths or `specs/gnoprove/**`.
- Reverting this single PR removes all added files with zero impact on contracts or existing tests.
