# gnoprove Design & Architecture

`gnoprove` is a front-end: it parses Gno packages, type-checks them with Go's `go/types`, translates both code and `// @` ghost specifications into [Viper](https://viper.ethz.ch) intermediate verification language, runs structural self-checks, and invokes Silicon (default) or Carbon (`-backend carbon`) as a black-box verifier.

## 1. Translation Pipeline

```text
  Gno source (+ optional -spec sidecar)
       │
       ▼
  Plain Gno (plain.go)
    • puts what is read before a later call on a line of its own, in the VM's order
    • the result is still Gno, so tests run both texts on the VM and compare
       │
       ▼
  gnolang AST + go/types type index (types.go, keyed by source position)
       │
       ▼
  Prelude & Pass 1 (prelude.go, globals.go, decls.go)
    • closure lifting & capture-cell discovery
    • package-variable write/escape/aliasing analysis
    • exposed-set points-to fixpoint (exposedset.go)
    • opaque-call & re-entrancy reachability (opaque.go, reentrancy.go)
       │
       ▼
  Pass 2 Viper emission (translatepkg.go, stmt.go, assign.go, translate.go, calls*.go, slices.go)
    • ghost clauses & speclib modules (spec.go, specexpr.go, ghostdecl.go, speclib.go)
    • optional -auto-fold predicate folding (autofold.go)
       │
       ▼
  Structural self-check (selfcheck.go)
    • catches undeclared identifiers, wrong arity, result mismatches, ghost/local collisions
       │
       ▼
  Silicon / Carbon backend + vacuity probes (-vacuity, vacuity.go) + certificate (cert.go)
```

**Single entry point rule:** Both CLI runs (`main.go`) and corpus reports (`report.go`) go through `translatePackage` (`translatepkg.go`), ensuring two-pass re-entrancy, global closures, and `selfCheck` run identically everywhere.

## 2. Type & Heap Encoding (`encoding.go`, `slices.go`, `body.go`)

| Gno construct | Viper representation | Notes |
| --- | --- | --- |
| Signed / unsigned integers (`int`, `int64`, `uint64`, `int8`, ...) | `Int` with width wrapping (`wrapI64`, `wrapU64`, `wrapI8`, ...) | Models GnoVM's wrap-around semantics; `-check-overflow` asserts mathematical bounds |
| Division / remainder (`/`, `%`) | `gnoQuo` / `gnoRem` | Truncates toward zero (matching Go/Gno), unlike Viper's Euclidean `\` / `%` |
| Strings (`string`) | `Seq[Int]` (UTF-8 bytes) | Exact byte length `|s|`, indexing, slicing, concatenation, and lexicographic `strLt` defined inductively |
| Fixed arrays (`[N]T`, including named arrays `type u256 [4]uint64`) | `Seq[V]` with length invariant `|a| == N` (or heap buffer when sliced) | Sliced local arrays move into a heap slice header so sub-slices share mutations |
| Slices (`[]T`) | `Ref` header with `slice_arr`, `slice_off`, `slice_len`, `slice_cap` + `aloc(arr, i).elem_T` | Aliased sub-slices share `slice_arr`; `viewT(s)` gives a pure `Seq[V]` for specifications |
| Maps (`map[K]V`) | `Ref` holding Viper `Map[K, V]` field `map_K_V` | Copying a map copies the `Ref`; mutations through aliases are visible |
| Struct values (`T`) | Algebraic datatype `T_v` (or heap `Ref` when addressed / boxed / package global) | Addressed struct locals (`&s` or pointer-receiver calls) live in `s_c: Ref` so both code and loop invariants share one heap location |
| Struct pointers (`*T`) | `Ref` with qualified heap fields `Owner_Field` | Heap fields always use the **qualified** type name so colliding structs (e.g. `md.Builder` vs `strings.Builder`) never mix |
| Interfaces (`any`, `I`) | `Ref` with `typeOf(x)` tag + injective box/unbox functions | Type assertions check `typeOf(x) == tag`; struct-value unboxing and slice unboxing preserve tags |
| Local variables whose address is taken or mutated in closures | Heap cell `x_c: Ref` with field `ptr_T` | Shadowed variables in sibling branches allocate distinct cells (`cellAllocObj`) |
| Closures (`func(...) { ... }`) | Lifted top-level method `litN` + `ClosureEnv(env)` predicate | Captures pass through `env`; calling an uncontracted function value invokes a dynamic stub and triggers re-entrancy/opaque forgets |
| Bitwise ops & floats | Uninterpreted functions (`bAnd`, `bOr`, `bShl`, `fEq`, `fRound32`) | Never guessed; `fEq` has no reflexivity axiom (NaN != NaN) |

## 3. Ghost Language & Specification Library (`spec.go`, `specexpr.go`, `speclib/`)

- **Inline or zero-edit sidecar:** Contracts live in `// @` comments directly above Gno declarations or in out-of-band `-spec <file>.spec.gno` sidecar files (zero edits to upstream source).
- **One expression language:** Specifications are written in Gno syntax (`requires`, `ensures`, `invariant`, `owns`/`reads`/`ownsAll`/`readsAll`, `for each`, `nopanic`, `decreases`) and translated against the same `go/types` scope as the body.
- **VM-oracle-verified `speclib/`:** Standard library and Gno ecosystem contracts (`avl/*`, `bptree/*`, `grc20/*`, `grc721/*`, `mux/*`, `chain/*`, `std/*`, ...) live under [speclib/](../speclib/). Every assumed contract has a matching test under `oracle/` executed on the real GnoVM via `scripts/check-premises.sh`, and certificates print every premise a proof relies on.

## 4. Realms, Ownership, Re-Entrancy & Cross-Package Soundness

### Realm stamps, ownership & frames (`realms.go`, `exposedset.go`)
- Every freshly allocated heap object is stamped with its owning realm (`rlm(x)`). Writes assert ownership (`rlm(x) == 1`).
- The **exposed set** is computed by a per-package points-to fixpoint: anything returned from an entry, stored in an exported variable, handed to another realm, or reachable from an exposed object is marked exposed; realm invariants over mutable exposed objects are refused.
- Crossing calls mint fresh frame identifiers (`frameOf(cur)`); `cross(r)` asserts `r` is the topmost crossing frame, catching stale `realm` values and illegal cur-calls.

### Re-entrancy & opaque calls (`reentrancy.go`, `opaque.go`, `calls_reach.go`)
- Viper's permissions are linear: a callee granted no permission provably cannot mutate the caller's heap. Because Gno forbids import cycles, static cross-package calls into read-only libraries cannot re-enter the caller.
- Through an **interface**, **function value**, or **external realm**, re-entrancy *is* possible. At every dynamic call site, `gnoprove` exhales and re-inhales every permission reachable through exported entries (unless guarded by a verified `noreentry` latch or an unexported, unaddressed, init-only global with zero refused functions). An exported entry, a function literal that leaves the package and, in a one-file run, the other files of the package all count as ways in (`outsiders.go`). An unwritten field is kept only where no outsider can own the object, since its owner may replace it whole.
- At **contract-less (opaque) foreign calls**, `gnoprove` forgets all reachable heap state (pointers, slices, maps, structs; nested pointers and nested slices are forgotten type-wide with `perm()` to remain injective under aliasing) or refuses by name when reach cannot be bounded (e.g., recursive/self-referential types). A package variable that holds a struct keeps its place, since assigning it writes its fields: only what is in the fields is forgotten.

## 5. Soundness Principles & Roads Not Taken

1. **Refuse rather than guess:** An unmodeled construct earns an explicit refusal message naming it. A wrong translation is worse than a refusal because it *verifies* a different program.
2. **Vacuity & self-checking on every proof:** `selfCheck` validates every emitted `.vpr` file before the backend sees it; `-vacuity` checks that every contract precondition is satisfiable and every method body can reach its exit.
3. **Why not a Gobra fork, K semantics, or evaluator-derived translation?**
   - **Gobra** targets standard Go (goroutines, channels, Go packages) and lacks Gno's realm ownership stamps, crossing frames, `cur`/`cross`, and out-of-band sidecar specs; maintaining a direct Gno-to-Viper translator keeps every Gno semantic rule first-class and testable against `gnovm`.
   - **K semantics** gives an executable specification but does not provide SMT-backed modular separation-logic verification for real multi-file realms.
   - **Evaluator-derived translation** inherits every interpreter detail (AST nodes, store plumbing, gas metering) that obscures modular contract proofs; instead, `gnoprove` keeps a compact separation-logic model and continuously tests every assumption against the real GnoVM (`scripts/check-premises.sh`, `oracle/FILETESTS`, `oracle/EXPOSURE_*`).

For full clause syntax, shipped modules, and the generated refusal catalogue, see [language.md](language.md). For what the model covers and does not promise, see [coverage.md](coverage.md) and [details.md](details.md).
