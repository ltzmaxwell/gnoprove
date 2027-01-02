# GnoVM Core Subset & Graded Verdicts

`gnoprove` models **GnoVM**, not Go. Where the GnoVM interpreter differs from
the Go compiler or runtime, a proof is only as honest as the subset whose VM
rules are written down and checked against the VM.

This document defines the **GnoVM core subset** (`core-v1`, pinned against
`GNO_COMMIT=0b32dcfaf72d`, gno `v1.10.0`, via `oracle/vmcore`) and the **graded verdict** rule:
only a full, vacuity-checked proof that stays inside the core subset **and the
tested range (§2)** with zero unchecked assumptions may say **`proved`**; every
other passing run says **`conditional`**, listing its unchecked assumptions **first**.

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

## 2. The tested range

The checker is tested as a whole, by random programs, by grids that run every
pair of features beside the VM and by attack rounds, on a **small range** of Gno
first. A passing run inside it prints `verified N functions`. Code outside is
translated and proved in the same way, but that part of the tool has had less
testing, so the run prints

```
OUTSIDE THE TESTED RANGE (proved like the rest, by a part of this tool that is less tested): floats (a.gno:3)
GRADE: conditional — unchecked assumptions: outside the tested range: floats
conditional 2 functions (outside the tested range: floats)
```

with exit code 0, JSON `"verdict": "conditional"` and `"outside_range"`, and a
certificate that says `PARTIAL` with the list in `result.outsideRange`. One
thing outside puts the whole package outside. `testedrange.go` reads the range
from the source, as a list of what is **inside**: a form it does not know is
outside.

| | Inside | Outside, by the name that is printed |
|---|---|---|
| **Values** | integers, `bool`, `string`, `address`, `error`; the package's own structs, slices, slices of structs, arrays of plain values, maps from a plain key; pointers to any of these (not to another pointer) | `floats`, `function values`, `interface values`, `a struct or array inside another value`, `a realm value that is kept` |
| **Objects** | an object that one thing holds: a package variable, a field, an element or a result. A local variable does not hold, however often it reads what a place holds; but what a local names itself may get one second name or one holder: `q := p`, also through a conversion, a cut `p[a:b]`, a pointer to the variable `&p`, or a function of the package that gives it back. Not counted: an argument of a call, a pointer to a part (`&p.n`, `&p[0]`), what a method call takes the address of, and the list `append` gives | `an object with two holders`: a parameter that is stored, a stored object that is returned, one stored twice, or stored and returned, also through a call, an address, a part of a list, or a package array that is cut to a list; what `*p` reads when `p` points to a local; a list of such objects that the package adds to and that also gets a second name anywhere in it (its elements, `len`, `range`, and a function that adds to no list may use it); a copied struct that has pointers, lists or maps in it, also by calling a method that takes the struct itself |
| **Statements** | `if`, `for`, `range` over a list, an array or a string, `switch`, `break`, `continue` | `range over a map`; `defer, goto, labels or fallthrough` (and `recover`) |
| **Calls** | the package's own functions and methods; functions over plain values of `strings`, `strconv`, `errors`, `html`, `math`, `math/bits`, `unicode`, `unicode/utf8`, `chain/markdown` and `p/nt/markdown/sanitize`; `strings.Builder`; who called (`Previous`, `Address`, `PkgPath`, `unsafe.CurrentRealm`, `unsafe.PreviousRealm`, `ChainDomain`) | `calls to another realm`, `objects of another package`, `a variable of another package`, `a function of another package that is not on the list` |
| **Rules** | `requires`, `ensures`, `preserves`, `decreases`, `invariant` (of a loop, the package or a type) over those values, with `old`, `len`, `cap`, `acc`, `owns`, `owned`, `reads`, `ownsAll`, `readsAll`, `forall` and `exists` over plain values; `use` of the models of the functions above | `nopanic`, `raw text in a rule`, `steps written for the prover` (`fold`, `assert`, `assume`, `pure`, ...), `helpers of the rules` (ghost declarations), `promises about callbacks`, `library models in a rule`, `a rule of a form that is not tested` |
| **Package path** | `gno.land/r/…`; `gno.land/p/…`, where a function that changes the package's own variables after its start is refused | `a package variable that changes, in a package with no realm path`: with no `// PKGPATH:` line and no gnomod.toml it may be a library, where the VM stops that write; `a conversion of what another realm may own`: the VM stops a realm that turns a caller's list or map into its own named type, and the run prints a `CUT` line |
| **The package the VM loads** | the folder's files but the tests (`_test.gno`, `_filetest.gno`) and names that start with a dot, under the path in gnomod.toml | `a package the VM does not load`, with the VM's own message; `a name to which the VM gives another type`; `a rule about package variables in a file this run does not read` |
| **Anything else** | | `code of a form that is not tested`, `code whose types are not all known` |

A thing moves inside only after it has a systematic test of its own and attack
rounds that find nothing.

---

## 3. What puts a run outside the core subset (`conditional`)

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

## 4. Graded verdicts

Every passing run projects one grade from `verdictRecord` (`core.go`, `verdict.go`):

- **`proved`**: backend verified, both vacuity probes `PASS/PASS`, full package covered, inside the tested range, zero uninterpreted domains, zero premises/assumptions/re-entry/writes-through, and no unproved recursive/wildcard termination claims.
  - CLI: `GRADE: proved (GnoVM core subset; zero unchecked assumptions)`
  - JSON / Cert: `"grade": "proved"`
- **`conditional`**: backend verified and vacuity passed, but the code lies outside the tested range (§2) or an item from §3 applies.
  - CLI: `GRADE: conditional — unchecked assumptions: <assumptions...>` (printed **before** the summary line)
  - JSON / Cert: `"grade": "conditional"`, `"unchecked_assumptions": [...]`
- **Failed / vacuous / refused / nothing-proved**: no grade is emitted (exit code non-zero).
