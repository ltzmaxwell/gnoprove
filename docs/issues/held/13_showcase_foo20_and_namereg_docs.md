# Local Showcase & Docs Notes (`F1` & `#8` — Not Filed as Upstream Bug Issues)

## F1 (Showcase Only): `r/demo/defi/foo20` exports `Ownable` and `Token`
Running `gnoprove -audit` on `gno.land/r/demo/defi/foo20/foo20.gno` (zero annotations needed) automatically flags:
```text
EXPOSED (left the realm; forgotten at every re-entry point): Ownable (an exported package variable); Token (an exported package variable)
```
Same underlying pattern as `#1` (realm handout / borrow rule #2), so kept as a standalone [gnoprove](https://github.com/ltzmaxwell/gnoprove) showcase (hardened & certified `5/5` functions under `examples/verified/realms/defi_foo20/`).

## #8 (Docs Only): `r/sys/namereg` — a GovDAO vote can rename any user
Intentional governance capability surfaced while verifying `r/sys/namereg/v0`; worth a one-line trust-model note in `r/sys/namereg` docs rather than a bug issue.
