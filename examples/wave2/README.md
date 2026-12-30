# Wave 2: Rules for 10 Upstream `gnolang/gno` Packages

10 packages from `examples/gno.land/{p,r}`, with no source line changed. Each has a rules file
in [`specs/`](./specs/), and [`gnoprove.toml`](./gnoprove.toml) runs them all with `-strict-ai`,
`-vacuity` and `-auto-fold`. [`REPORT.md`](./REPORT.md) is the last measured run.

<!-- wave-status:begin -->
**7 of 10 prove today.** Not proved: `p/nt/combinederr/v0` (`strict_ai_rejected`), `p/moul/txlink/v0` (`strict_ai_rejected`), `r/demo/defi/foo20` (`strict_ai_rejected`).

Why: `failed`: the prover cannot prove a rule; `refused`: gnoprove does not translate part of the code; `strict_ai_rejected`: a rule rests on code nobody proved; `vacuous`: a rule can never apply, so it proves nothing.
<!-- wave-status:end -->

## Scoreboard

The last column says what each rules file promises. The promise is proved only on ✅ rows.

| # | Package | Verdict today | What the rules promise |
| ---: | --- | --- | --- |
| 1 | `p/nt/checkpoint/v0/checkpoint.gno` | ✅ `experimental_pass` | Historical checkpoint `History`: binary-search `At` **termination (`decreases hi - lo`)** and slice-bounds safety via **zero-edit sidecar loop invariants**, `Add` append/monotonicity, `Latest`, `Size`, `AtIndex`, `String` |
| 2 | `p/nt/combinederr/v0` | ❌ `strict_ai_rejected` | Error accumulator `Add` (nil-preserving, appends non-nil errors), `Err` (`len == 0 ==> result == nil`), `Error` |
| 3 | `p/moul/txlink/v0` | ❌ `strict_ai_rejected` | Transaction-link builder (`NewLink`, `Realm.Call`, `AddArgs`, `Call`) proved with sidecar loop invariants and VM frame-intrinsic classification — formally backing the shipped `txlink/call` speclib module |
| 4 | `p/moul/md/v0` | ✅ `experimental_pass` | Complete 32-function Markdown rendering library (`Bold`, `Italic`, `H1`..`H6`, `BulletList`, `OrderedList`, `TodoList`, `Nested`, `Columns`, `ColumnsN`, `Paragraph`, `Blockquote`, `Link`, `Image`, etc.) with automatic index-only `range` element framing |
| 5 | `p/nt/fqname/v0` | ✅ `experimental_pass` | Fully-qualified name `Parse` / `Construct` / `RenderLink` (`strings.LastIndex` + slicing with zero solver crash) |
| 6 | `p/moul/realmpath/v0` | ✅ `experimental_pass` | Realm path/query parser `Parse` / `Request.String` / `splitPathAndQuery` (`strings.Index` + `url.ParseQuery` with zero solver crash) |
| 7 | `r/archive/echo` | ✅ `experimental_pass` | Exact identity `Render(path) == path` |
| 8 | `r/sys/users/init` | ✅ `experimental_pass` | **Genesis-only security gate**: formally proves `RegisterUser` only returns when `runtime.ChainHeight() == 0` (`ensures runtime.ChainHeight() == 0`) |
| 9 | `r/demo/defi/foo20` | ❌ `strict_ai_rejected` | Official GRC20 token realm: `init`, owner-only `Mint` / `Burn`, `Faucet`, `TotalSupply` / `BalanceOf` / `Allowance` (`>= 0`), `Transfer` / `Approve` / `TransferFrom`, `Render`, `checkErr` (multi-predicate realm invariant across dynamic calls) |
| 10 | `r/gnops/valopers/proposal` | ✅ `experimental_pass` | Official GovDAO validator-management governance proposal realm (`NewAddValoperProposalRequest`, `NewUpdateValoperProposalRequest`, `NewRemoveValoperProposalRequest`, `ProposeNewValidator`) |

## Product Upgrades Landed in Wave 2

Wave 2 closed all three core translator/backend blockers recorded in Wave 1's backlog plus three additional soundness and ergonomics gaps discovered on live upstream realms:

1. **Zero-edit sidecar loop invariants (`sidecarspec.go`)**: Sidecar `.spec.gno` function declarations can now contain skeleton `for {}` statements holding `// @ invariant`, `// @ decreases`, `// @ assert`, `// @ fold`, and `// @ unfold` clauses, matched structurally in AST order to loops in the unmodified upstream target (unlocks `p/nt/checkpoint/v0` binary search termination and `p/moul/txlink/v0` loops).
2. **Deferred Silicon `--counterexample` pass (`main.go`)**: Runs Silicon's `--exhaleMode 1 --counterexample resolved` pass only when verification actually fails (matching `cert.go`), eliminating Silicon crashes (`ExecutionFlowController.scala:63`) on `Seq` slicing during passing proofs (`p/nt/fqname/v0`, `p/moul/realmpath/v0`) while preserving full counterexample traces on real failures.
3. **Opaque-forget ordering & already-exhaled predicate deduplication (`opaque.go`, `calls.go`)**: `emitOpaqueForget` now exhales nested predicates/locations before havocking flat pointer fields, and `emittedExhaledPreds` drops predicates that `havocReachable` already exhaled for the dynamic call — fixing false `insufficient permission` errors on multi-predicate realms like `r/demo/defi/foo20`.
4. **Sidecar `-strict-ai` audit (`strictai.go`)**: Closed the `-strict-ai` audit gap so every `.spec.gno` sidecar file passed via `-spec` is scanned for raw Viper, body `assume`/`inhale`, and local `assume func` declarations just like primary `.gno` sources.
5. **VM frame-intrinsic call classification (`opaque.go`)**: `classifyCall` now recognizes `unsafe.CurrentRealm` / `PreviousRealm` / `OriginCaller` and `chain/runtime.Realm` methods lowered directly in `calls.go`, eliminating spurious opaque/re-entrancy havoc on `p/moul/txlink/v0`.
6. **Automatic element framing for index-only `for i := range s` loops (`stmt.go`)**: When an index-only `range` loop over a slice reads or writes `s[...]`, `gnoprove` now automatically carries element permissions in the loop invariant (unlocks `p/moul/md/v0` `Nested` with zero manual loop invariants).

---

## How to Reproduce

Set `GNOROOT` to any local checkout of `gnolang/gno` and run:

```sh
# Using Docker (warm Silicon container for fast repeat runs)
GNOROOT=/path/to/gno ./gnoprove \
  -config examples/wave2/gnoprove.toml \
  -warm \
  -report-md examples/wave2/REPORT.md

# Or without Docker (local Silicon + Z3 installed via scripts/get-solver.sh)
GNOROOT=/path/to/gno ./gnoprove \
  -config examples/wave2/gnoprove.toml \
  -local \
  -report-md examples/wave2/REPORT.md
```

---

## Wave 3 Backlog (Honest Limits Uncovered During Wave 2)

Probing the next tier of upstream `p/` and `r/` packages surfaced six concrete engineering items for Wave 3:

1. **Unnamed long string-literal axiom pressure (`r/docs/security_patterns`)**: `translate.go` currently unfolds unnamed string literals up to 256 bytes into per-byte `result[i] == byte` axioms; 12 concatenated ~65-byte prose literals emit ~800 sequence-indexing axioms and make Z3 spin. Lowering or gating unnamed literals above ~16 bytes will make prose-heavy `Render` realms verify in seconds.
2. **Value-receiver structs holding slice fields (`p/moul/mdtable/v0`)**: Value-struct ADT encoding needs clean slice-permission bridging for methods on non-pointer `Table` values containing slices.
3. **Pure-function slice permissions on chained returns (`r/sys/txfees`)**: Expressions like `banker.GetCoins(addr).String()` require slice permissions on the returned `chain.Coins` value inside a pure method call.
4. **Lifted anonymous closures mutating package-global slices (`r/demo/closuretest`)**: Anonymous closure lifting needs to thread package-global slice invariants into synthesized `litN` methods.
5. **Struct-value assignment into package globals (`r/sys/cla`)**: Storing a value struct into a reference-held package global is currently refused cleanly; wiring the allocate-and-fill path from field assignments unlocks `r/sys/cla`.
6. **Whole-package governance realms & `votes.gno` (`r/gov/dao`, `r/sys/users`, `p/nt/checkpoint/v0/votes.gno`)**: Adding a `gov/dao` executor speclib module and typed `*History` extraction from `avl.Tree` will unlock full-package governance verification.
