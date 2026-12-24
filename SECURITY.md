# Security Policy — Reporting & Handling Wrong Proofs

`gnoprove` is a formal verification front-end for Gno smart contracts. Its
highest-severity security failure is a **wrong proof (soundness bug)**: any
core run that accepts a broken contract or hides an assumption.

## What counts as a soundness vulnerability

Report any of the following as a security vulnerability:

1. **Wrong proof on a core path:** Running a core command (`-verify -vacuity`,
   `-cert`, or `-recheck`; see [docs/stability.md](docs/stability.md)) prints
   `"verified"`, records `"PROVED"`, or exits `0` for a Gno contract that the
   real GnoVM breaks on a reachable execution.
2. **Hidden assumption or verdict bypass:** A raw Viper assumption, bodiless
   stub, assumed sibling, `-lean-manifest` entry, `-func`/`-safety`/`-gate`
   filter, experimental mode, or backend error/timeout is omitted from
   `PREMISES`, `ASSUMED`, or the certificate verdict, or causes an
   experimental/filtered path to emit `"verified"` or `"PROVED"`.
3. **Shipped `speclib/` mismatch:** An `assume func` or `assume pure func`
   clause in `speclib/` disagrees with the real GnoVM.
4. **Tooling/wrapper security bugs:** Command injection, path traversal, or
   arbitrary file overwrite in CLI, `-recheck`, LSP, or `cmd/gnoprove-mcp`.

**Not soundness bugs** (documented limits in [docs/trust.md](docs/trust.md)):
- Constructs refused cleanly by name ([docs/language.md#refusals](docs/language.md#refusals)).
- Properties explicitly outside the model in [docs/trust.md](docs/trust.md)
  (gas metering, persistence limits, uninterpreted float arithmetic or bit
  operations, partial correctness without `decreases`, panics without `nopanic`).
- Weak user specifications (such as `ensures true` or framing-only contracts;
  use `gnoprove -mutate` to measure specification strength).

## How to report a wrong proof

**Do not open a public GitHub issue** for an unpatched soundness bug,
especially if live realms or published certificates may rely on the affected
version.

1. Open a private **GitHub Security Advisory** on this repository
   (`Security -> Advisories -> Report a vulnerability`).
2. Include a minimal reproducer:
   - The smallest `.gno` file(s) (and any `.spec.gno` / `-speclib` files) that
     produce the wrong proof.
   - The exact command line, flags, and full output of `gnoprove -version`
     (prover version, git commit, Silicon/Carbon image digest, and Z3 version).
   - A `gno test` witness (or concrete input trace on pinned `GNO_COMMIT`)
     showing that the real GnoVM violates the proved contract — or the
     certificate / CLI output showing the omitted premise or verdict bypass.

**Response targets:**
- Acknowledgement within **3 business days**.
- Reproduction and impact classification within **7 business days**.
- Coordinated disclosure with affected realm maintainers before publishing the
  advisory and patch.

## How a wrong proof is handled

Every confirmed soundness report goes through five mandatory steps:

1. **Reproduce & classify.** Reproduce against the pinned GnoVM (`GNO_COMMIT`)
   and Silicon/Carbon backend, and classify the root cause:
   - *Translator / encoding bug* (e.g., missing havoc, wrong Gno semantics,
     unsound axiom),
   - *Verdict / vacuity / certificate / `-recheck` plumbing bug*,
   - *Shipped `speclib/` premise bug*, or
   - *Backend / solver / container image bug* (Silicon, Carbon, or Z3).
2. **Fix the whole class.** Patch the entire construct class (or refuse it by
   name when no sound encoding exists). A narrow workaround for a single syntax
   spelling is not accepted.
3. **Permanent regression guards.** Add:
   - a failing-before-fix unit/prover test in `must_reject_test.go` (or
     `trust_test.go`), and
   - a permanent reproducer seed under `testdata/hunt-seeds/` so nightly
     `scripts/hunt.sh` runs continuously verify the class stays closed.
4. **Security advisory.** Publish a GitHub Security Advisory recording:
   - the affected commit range and release versions,
   - the affected language construct, `speclib/` module, CLI flag, or solver
     image digest,
   - the exact **certificate invalidation scope** (below), and
   - the fixed commit SHA and release tag.
5. **Version bump & changelog.** Tag a new semantic version release (`vX.Y.Z`
   bump in `version.go` and a new git tag) and document the fix under a
   **Security / Soundness** heading in `CHANGELOG.md` citing the advisory ID
   and commit SHA. Soundness fixes are never silently back-dated into an
   existing tag.

## Which earlier certificates are void

Every `gnoprove/cert/v2` certificate records `prover.version`, `prover.commit`,
`prover.args`, `backend.image`, `backend.z3`, `package.srcHash`,
`package.speclibHash`, and `result.{verdict,premises,premisesTested,premisesLean}`.

When a soundness advisory is published for affected versions/commits `V`:

| Bug class | Certificates that are **VOID** |
| --- | --- |
| **Global verdict, vacuity, `-recheck`, or premise-accounting bug** | **All** `PROVED` and `PARTIAL` certificates whose `prover.commit` or `prover.version` falls in `V`. |
| **Translator / encoding bug affecting construct or flag `C`** | Every `PROVED` and `PARTIAL` certificate whose `prover.commit` / `prover.version` falls in `V` and whose certified package uses construct or flag `C` (when uncertain whether a package uses `C`, treat the certificate as void until re-checked). |
| **Shipped `speclib/` premise bug in module `M`** | Every certificate whose `prover.commit` / `prover.version` falls in `V` and whose `result.premises` or `result.premisesTested` references a declaration from `M`. |
| **Backend / Z3 / Docker image bug** | Every certificate whose `backend.image` (or `backends.<engine>.image`) or `backend.z3` matches the affected solver version or image digest. |

**A void certificate must not be relied on as proof of correctness.**

### Re-checking and re-issuing certificates after a fix

After upgrading to the patched release (`gnoprove -version` at or after the
advisory's fixed tag):

```sh
# 1. Re-check an existing certificate against the patched prover
#    (pass -recheck-any-image only if the advisory bumped the solver image digest):
gnoprove -recheck path/to/cert.json path/to/pkg

# 2. Re-issue a fresh certificate stamped with the patched version and commit:
gnoprove -cert path/to/cert.json -pkgpath <pkgpath> [-spec path/to/file.spec.gno] path/to/pkg
```

For concrete precedent, see the four pre-2026-11-12 legacy certificates noted in
[docs/details.md](docs/details.md#what-it-does-not-promise): they were
invalidated by the cross-package opaque-call havoc fix and fail `-recheck`
until their foreign calls carry VM-tested contracts and they are re-issued.
