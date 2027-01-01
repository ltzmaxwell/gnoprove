# GnoVM Core Subset & Graded Verdicts

`gnoprove` models **GnoVM**, not Go. Where the GnoVM interpreter differs from
the Go compiler or runtime, a proof is only as honest as the subset whose VM
rules are written down and checked against the VM.

This document defines the **GnoVM core subset** (`core-v1`, pinned against
`GNO_COMMIT=0b32dcfaf72d`, gno `v1.10.0`, via `oracle/vmcore`) and the **graded verdict** rule:
only a full, vacuity-checked proof that stays inside the core subset with zero
unchecked assumptions may say **`proved`**; every other passing run says
**`conditional`**, listing its unchecked assumptions **first**.

---

## 1. GnoVM rules for the core subset (not Go's)

| Area | GnoVM rule (modelled in `core-v1`) | Where GnoVM differs from Go / why it matters |
|---|---|---|
| **Integers** | `int` and `uint` are 64-bit (`int64` / `uint64`); all sized integer arithmetic (`int8`..`int64`, `uint8`..`uint64`) wraps in two's complement (`wrapI8`..`wrapU64`). Division and remainder truncate toward zero, panic on divisor `0`, and wrap signed `MinInt / -1` to `MinInt` for every signed width (e.g., `int64`, `int8(-128)/-1 == -128`, with `% -1 == 0`). | Go leaves `int`/`uint` width architecture-dependent; Viper's native `/` and `%` are Euclidean rather than truncating toward zero (`gnoQuo`/`gnoRem`). Overflow is not a panic unless `-check-overflow` is explicitly requested. |
| **Strings** | Immutable UTF-8 byte sequences (`len(s)` counts bytes, `s[i]` yields a byte `uint8`, `range s` decodes runes — yielding `U+FFFD` with width 1 on invalid UTF-8 bytes). | Strings are values, never mutable backing arrays; byte length differs from rune count on multibyte UTF-8. |
| **Arrays vs slices/maps** | Fixed-size arrays `[N]T` are copied and **detached** on whole-array assignment, also when read from storage (`oracle/realms/storedcopy`; older VMs shared the inner parts); slices share backing arrays with explicit offset/length/capacity; maps are reference-backed and iteration order is unspecified (`MapEnum`). | GnoVM detaches array values on assignment (`fault-arrayassign.gno`), unlike Go's in-place copy semantics on shared references. |
| **Execution & panics** | Single-threaded, deterministic transaction execution. `panic(v)` aborts control flow (`assume false`). `recover()` and `revive()` are refused because they resume paths the model cuts. | No goroutines or channels; panic-freedom requires an explicit `// @ nopanic` proof. |
| **Outside calls (Lean `OutsideCall` rule)** | After any call that may run code outside the package, **forget everything except**: (1) local variable values, (2) scalar fields of private objects allocated in the function and used only as `x.f`, and (3) frozen unexported globals written only by `init`. | Exported globals can change even when the package never writes them by name, if any exported function writes through a caller-supplied pointer (`testdata/outside_call.gno`, `examples/lean-spike/OutsideCall.md`). |
| **Realms & storage ownership** | Cross-realm calls (`cross(cur)`) advance the realm call frame (`runtime.CurrentRealm()` / `PreviousRealm()`). GnoVM enforces realm write ownership at finalize: mutating a foreign realm's object or a readonly value aborts. | Go has no realm ownership or `cross(cur)` frame model; inter-realm write ownership is tracked separately via realm stamps, `EXPOSED`, and `WRITES-THROUGH`. |

---

## 2. What puts a run outside the core subset (`conditional`)

A passing verification run is graded **`conditional`** (never **`proved`**) if
**any** of the following hold; unchecked assumptions are always listed **first**:

0. **Missing emitted-Viper scan (fail-closed)**
   - Any verdict record constructed without scanning both the emitted Viper and translator state (`!ViperScanned`).
1. **Uninterpreted value domains**
   - Floating-point values/operations (`domain Flt`: `float32`, `float64` are uninterpreted beyond exact `int` round-trips inside `[-2^53, 2^53]`).
   - Bitwise operations (`domain Bits`: `&`, `|`, `^`, `<<`, `>>`, `&^`, unary `^` have zero axioms).
2. **Unchecked or external premises**
   - Unchecked `PREMISES` (`assume func`, raw Viper `assume`/`axiom`/`inhale`, unverified `speclib/` clauses).
   - Lean-manifest premises (`claimed in Lean, not checked` by `gnoprove`).
   - `ASSUMED` functions (body not translated; contract taken on trust).
   - `nopanic` stub premises (external/stub callees assumed not to panic under `// @ nopanic`).
   - `INFERRED` ownership clauses (implicit `owned(p)` preconditions synthesized on unannotated functions).
   - Oracle-tested `PREMISES` (shipped `speclib/` clauses tested on GnoVM by `scripts/check-premises.sh` — VM-sampled, not formally proved).
   - `READS` (assumed pure/functional on their arguments), bound `CALLBACKS`, dynamic `RE-ENTERED` call sites, or inter-realm `WRITES-THROUGH` checks.
3. **Unproved termination**
   - Any recursive function without a `// @ decreases` measure, or any `// @ decreases *` wildcard (partial correctness only; loops without `decreases` are also partial correctness unless bounded).
4. **Incomplete coverage or non-core mode**
   - Any untranslated/dropped or refused function (`-partial`).
   - Filtered scope (`-func`, `-safety`, `-gate`), package `-excerpt`, or any experimental mode (`docs/stability.md`).

---

## 3. Graded verdicts

Every passing run projects one grade from `verdictRecord` (`core.go`, `verdict.go`):

- **`proved`**: backend verified, both vacuity probes `PASS/PASS`, full package covered, zero uninterpreted domains, zero premises/assumptions/re-entry/writes-through, and no unproved recursive/wildcard termination claims.
  - CLI: `GRADE: proved (GnoVM core subset; zero unchecked assumptions)`
  - JSON / Cert: `"grade": "proved"`
- **`conditional`**: backend verified and vacuity passed, but at least one item from §2 applies.
  - CLI: `GRADE: conditional — unchecked assumptions: <assumptions...>` (printed **before** the summary line)
  - JSON / Cert: `"grade": "conditional"`, `"unchecked_assumptions": [...]`
- **Failed / vacuous / refused / nothing-proved**: no grade is emitted (exit code non-zero).
