# Local Showcase & Docs Notes (`F1` & `#8` — Not Filed as Upstream Bug Issues)

## F1 (Showcase Only): `r/demo/defi/foo20` exports `Ownable` and `Token`
- **What `gnoprove` showed (zero annotations needed)**:
  ```text
  EXPOSED (left the realm; forgotten at every re-entry point): Ownable (an exported package variable); Token (an exported package variable)
  ```
- **Hardened & certified version**: [`examples/verified/realms/defi_foo20/foo20.gno`](../../examples/verified/realms/defi_foo20/foo20.gno) (`5/5` functions verified, `vacuity PASS/PASS`, reproducible [`certificate.json`](../../examples/verified/realms/defi_foo20/certificate.json)) + [`broken_unauth_mint.gno`](../../examples/verified/realms/defi_foo20/broken_unauth_mint.gno).
- Same underlying pattern as `#1` (`handout_twotx.txtar`), so kept as a `gnoprove` showcase rather than a separate upstream bug.

## #8 (Docs Only): `r/sys/namereg` — a GovDAO vote can rename any user
- Confirmed while verifying `names-namereg.json` (`r/sys/namereg/v0` + `r/sys/users`). Intentional governance power rather than a bug; worth a one-line trust-model note in `r/sys/namereg` docs.
