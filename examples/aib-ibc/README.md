# Partial Formal Verification of All in Bits IBC v2 & Governance Realms (`allinbits/gno-realms`)

**Phase 1 formal verification** of All in Bits' official Gno IBC v2 core, governance, and security-gate packages from [`allinbits/gno-realms`](https://github.com/allinbits/gno-realms) (pinned at commit `60d6e5f6fef1755e22e3b671749a0c76b0f8f68e`) using **Viper Silicon + Z3** via out-of-band `-spec` sidecars — **zero bytes of `allinbits/gno-realms`'s production `.gno` files were modified**.

**3 of the 7 targets prove with `v0.7.3`** (`decisions/v0`, `emit.gno` and `app.gno`); earlier versions of this page said all 7 did. All run under `-verify -vacuity` using user `-speclib` modules in [`speclib/aib/`](./speclib/aib/). Every assumed premise is printed on `PREMISES` and checked for satisfiability by `-vacuity`; because user `-speclib` modules contain `assume func` axioms, these runs do **not** run under `-strict-ai`.

---

## What Proves Today

| Target | Today | Why it stops |
|---|---|---|
| `p/aib/decisions/v0` | proves, 24 selected functions | |
| `r/aib/ibc/core/emit.gno` | proves, 12 functions | assumes the rule of `assertProxyRealm` |
| `r/aib/ibc/core/app.gno` | proves, 8 selected functions | assumes the rules of `admin.gno` and `authority/v0`, which do not prove |
| `p/aib/authority/v0` | fails | `Authority.Members`: the returned slice lacks a permission |
| `p/aib/ibc/host/v0/packet_key.gno` | fails | all 6 functions: "the result is not a nil slice" is not proved |
| `r/aib/ibc/core/admin.gno` | refused | line 69: `auth.AddMember` is read as writing another package's fixed state |
| `r/aib/ibc/ibcgov/ibcgov.gno` | fails | `init`: gnoprove cannot tell that `core.RegisterApp` leaves the `App` it is handed alone; `u64s`: `n >= 0` is not proved |

`sh examples/aib-ibc/verify.sh` runs all seven and prints the count.

---

## What Each Rules File Promises

| Target Package / File | Functions Covered (Rules / Source) | Verifier Status | Key Security Properties the Rules State | Key Limits / Unproved Guards |
|---|---|---|---|---|
| `gno.land/p/aib/authority/v0` | **7 / 7** source (**8** Viper methods incl. `lit1`) | **NOT PROVED TODAY** (Silicon + `-vacuity`, on `-speclib` premises) | **Non-empty authority invariant (`asize >= 1`)** across every constructor and mutator; `New` installs `GovDAOPath`; one-way `bootstrapped` latch; caller membership enforcement (`amember(a.members, callerOf(rlm))`) on `Assert`, `AddMember`, `RemoveMember`; non-interference on other members | **`Authority.Assert`'s `rlm.IsCurrent()` anti-replay guard is NOT proved** (`IsCurrent` is an uninterpreted havoc stub in non-realm `p/` files; deleting `if !rlm.IsCurrent()` still verifies) |
| `gno.land/p/aib/decisions/v0` | **24 / 25** core source (`-func` filtered: **24 / 28** Viper funcs, **26 / 30** methods incl. `lit1`, `lit3`; excludes `Ledger.Page`) | **VERIFIED (filtered)** (Silicon + `-vacuity`, on `-speclib` premises) | **`Decision.Copy` strips `Params = nil`**; mutually exclusive 4-state machine (`cancelled`/`spent`/`applied`/`pending`); monotonic `Ledger.Record` sequence (`l.seq == old(l.seq) + 1`); **`Ledger.Due` enforces pending state and timelock (`now >= d.Due`)**; `Ledger.Cancel` rejects missing/non-pending decisions; `Expired` (`now - made > Deadline` for non-negative clocks); `DAOGoverns` yield predicate. **Also uncovered a real GnoVM-confirmed panic bug in `Ledger.Get/Find/Due/Cancel` (see below).** | `Ledger.Page` Markdown renderer is excluded via `-func` |
| `gno.land/p/aib/ibc/host/v0/packet_key.gno` | **6 / 6** source (**6** Viper methods) | **NOT PROVED TODAY** (Silicon + `-vacuity`, on `-speclib` premises) | **ICS-024 key length & tag-byte separation**: exact lengths (`len(clientID)+1` for prefixes, `len(clientID)+9` for full keys) and pairwise-distinct domain tag bytes (`1`, `2`, `3`) at `view(result)[len(clientID)]` | Rests on assumed `encoding.Uint64ToBigEndian` length premise (`len == 8`); **`clientID` prefix bytes and `sequence` suffix bytes are NOT constrained** (zeroing them still verifies) |
| `gno.land/r/aib/ibc/core/admin.gno` | **23 / 23** source (**24** Viper methods incl. `lit1`) | **NOT PROVED TODAY** (Silicon + `-vacuity`, on `-speclib` premises) | **`assertGovernance` enforces `cur.Previous().PkgPath() == IBCGovPath`**; `AddAuthorityMember` / `RemoveAuthorityMember` enforce `IBCGovPath`, forbid removing `IBCGovPath`, and preserve `IBCGovPath` membership and `paused`; `Pause`/`pause` gated by `auth.Assert` and set `paused = true`; `Unpause` gated by `IBCGovPath` and clears `paused = false`; `RetireClient`/`RetireClientPort` enforce `IBCGovPath`, client existence, and pre-call `!old(inBSet(store.retired, ...))`; `AddRelayer`/`RemoveRelayer` enforce `IBCGovPath`; `ensureAuthorizedRelayer`/`ensureRelayerFor` return `originCaller()` | **Post-call `bptree` effects, relayer whitelist enforcement, `IsClientRetiredAny` converse, and `ensureNotRetiredFor` per-port checks are NOT proved** (conservative `bptree` re-entry havoc + partial retirement specs; see below) |
| `gno.land/r/aib/ibc/core/app.gno` | **8 / 12** core source (`-partial -func` filtered: **8** Viper methods; excludes `ApproveApp`, `RejectApp`, `rejectApp`, `UnpauseApp`) | **VERIFIED (filtered)** (Silicon + `-vacuity`, **conditional on the rules of `admin.gno` and `authority/v0`, not proved today**) | **`RegisterApp` rejects user calls (`!cur.Previous().IsUser()`), forbids overwriting an active port (`!old(has(store.routes, portID))`), and activates trusted-namespace callers (`strings.HasPrefix(..., "gno.land/r/aib/") ==> has(store.routes, portID) && PkgPath/Address/!Paused`)**; `PauseApp`/`pauseApp` gated by `auth.Assert` and set `store.routes[portID].Paused = true`; `setAppPaused` preserves all other routes; exact `AppPkgPath`, `IsAppPending`, `IsAppPaused`, `pendingKey` | **Untrusted-caller non-activation and `pendingApps` queuing in `RegisterApp` are NOT proved** (`bptree.Set` havocs `store.routes` and `store.pendingApps`; a broken copy that activates untrusted callers still verifies). `ApproveApp`, `RejectApp`, `rejectApp`, `UnpauseApp` are excluded |
| `gno.land/r/aib/ibc/core/emit.gno` | **12 / 12** source (**11** exported `Emit*` + `emitPacketEvent` = **12** Viper methods) | **VERIFIED** (Silicon + `-vacuity`, **conditional on assumed `assertProxyRealm`**) | **Conditional proxy-realm gate invocation**: all 11 exported `Emit*` entrypoints establish `rlm.PkgPath() == corePkgPath` by calling `assertProxyRealm(0, rlm)` | **Rests entirely on the assumed sibling contract of `assertProxyRealm`** (`speclib/aib/core_emit_deps.spec`, defined in `upgrade.gno:152-156`). Emptying `assertProxyRealm`'s body in `upgrade.gno` still verifies `emit.gno` |
| `gno.land/r/aib/ibc/ibcgov/ibcgov.gno` | **9 / 9** source (**8** ann + `now` = **9** Viper methods) | **NOT PROVED TODAY** (Silicon + `-vacuity`, on `-speclib` premises) | **`init` establishes non-empty `governor`**; **`chainHeight() >= 1`**; exact `who`, `itoa`, `u64s`; `isIdent` (`1 <= len <= max`) and `isDenom` (`1 <= len <= 128`) length rejection; `splitList` ownership & bounds | Rests on shipped `std/*` + `aib/core_app_client` premises |

**Totals (Phase 1, not all proved today):** **89** source functions covered by rules across **4 packages / 7 files** (2 targets filtered via `-func`: `decisions/v0` 24/25 and `app.gno` 8/12). All 7 targets rely on user `-speclib` premises printed on `PREMISES` (not checked by `-strict-ai`).

---

## What Is NOT Proved (Withdrawn Claims & Known Surviving Mutants)

Every item below was checked against broken copies and is **explicitly outside** what the Phase 1 rules state. "Proved" and "still verifies" below describe earlier runs: `authority/v0`, `packet_key.gno` and `admin.gno` do not prove today.

1. **`emit.gno` `assertProxyRealm` implementation:** All 11 `Emit*` proofs rest on the assumed contract `assume func assertProxyRealm(_ int, rlm realm) ensures rlm.PkgPath() == corePkgPath` in [`speclib/aib/core_emit_deps.spec`](./speclib/aib/core_emit_deps.spec). Single-file verification of `emit.gno` checks only that every `Emit*` function calls `assertProxyRealm(0, rlm)`, not the body of `assertProxyRealm` in `upgrade.gno`.
2. **`RetireClient` / `RetireClientPort` post-call effect (`admin.gno`):** Proved only for pre-call governance, client existence, and `!old(inBSet(store.retired, ...))`. Because `client.gno:35` passes a closure to `bptree.Iterate`, gnoprove soundly havocs `store.retired` across `store.retired.Set(...)`, so a broken copy where `RetireClient` does not retire the client still verifies.
3. **`AddRelayer` / `RemoveRelayer` post-call effect (`admin.gno`):** Proved only for the `IBCGovPath` governance gate (`cur.Previous().PkgPath() == IBCGovPath`). Because `bptree` calls havoc `relayers`, a broken copy where `AddRelayer` calls `Remove` instead of `Set` still verifies.
4. **`ensureAuthorizedRelayer` / `ensureRelayerFor` whitelist check (`admin.gno`):** Proved only for `result == originCaller()`. Because `bptree.Size()` and `bptree.Has(...)` havoc `relayers` between calls, deleting the `relayers.Has` whitelist check still verifies.
5. **`Authority.Assert` `IsCurrent()` guard (`p/aib/authority/v0/authority.gno:72`):** Proved only for caller membership (`amember(a.members, callerOf(rlm))`) and state preservation. In non-realm `p/` packages `rlm.IsCurrent()` is modelled as an uninterpreted havoc stub (`speclib/std/realm.spec`), so deleting `if !rlm.IsCurrent()` still verifies.
6. **`RegisterApp` untrusted-caller branch (`app.gno:56`):** Proved only for `!IsUser()`, `!old(has(store.routes, portID))`, and the **one-way** trusted-namespace implication `strings.HasPrefix(..., "gno.land/r/aib/") ==> has(store.routes, portID) && ...` (NOT "iff"). Because `store.pendingApps.Set(...)` havocs `store.routes` and `store.pendingApps`, a broken copy that activates untrusted callers in `store.routes` still verifies.
7. **`packet_key.gno` `clientID` prefix and `sequence` suffix bytes:** `p_ibc_host_packet_key.spec.gno` constrains output length and the single domain tag byte at `view(result)[len(clientID)]`, leaving prefix bytes `[0..len(clientID)-1]` and sequence bytes `[len(clientID)+1..len(clientID)+8]` unconstrained. A broken copy that zeroes `clientID` and `sequence` bytes still verifies; full collision resistance across distinct `(clientID, sequence)` pairs is not proved.
8. **`IsClientRetiredAny` converse (`admin.gno`):** `r_core_admin.spec.gno` proves only the one-way implication `inBSet(store.retired, clientID) ==> result`, NOT biconditional equality (an implementation returning `true` unconditionally still verifies).
9. **`ensureNotRetiredFor` per-port checks (`admin.gno`):** `r_core_admin.spec.gno` proves only the whole-client guard `!inBSet(store.retired, clientID)`, NOT per-port retirement checks over the `payloads` slice loop.

---

## Real Finding Surfaced by Formal Verification (Confirmed on GnoVM)

### Out-of-Range `id` Panic in `gno.land/p/aib/decisions/v0` (`Ledger.Get`, `Ledger.Find`, `Ledger.Due`, `Ledger.Cancel`)

- **Location:** `gno.land/p/aib/decisions/v0/decisions.gno:126-146`
- **Exposed Realm Entrypoints:** `gno.land/r/aib/ibc/ibcgov/ledger.gno:147` (`Execute`), `216` (cancel execution), `234` (`NewCancelRequest`), `245` (`Decision(id int64) (decisions.Decision, bool)`).
- **Root Cause:** `key(id int64)` pads the decimal string to 12 digits with `strings.Repeat("0", 12-len(s)) + s`. When `id >= 1_000_000_000_000` (13 digits) or `id <= -100_000_000_000` (`-` + 11 digits = 13 chars), `12 - len(s)` is negative and `strings.Repeat` panics with `panic: strings: negative Repeat count`.
- **Inconsistency with `Ledger.JSON`:** In `Ledger.JSON(from)` (`decisions.gno:310-314`), the authors explicitly guarded against this exact failure mode:
  ```go
  if from > l.seq {
      // Past the last decision: an empty page, never a key wider than the
      // ledger's own (a from of 10^12 or more).
      return "{\"entries\":[],\"next\":0}"
  }
  ```
  However, `Ledger.Get(id)` (and transitively `Find`, `Due`, and `Cancel`) lacks this guard.
- **Confirmed on Real GnoVM** (against unmodified `allinbits/gno-realms@60d6e5f` via `gno test`):
  - `l.Get(1_000_000_000_000)` → `panic: strings: negative Repeat count` (contract says *"or nil"*)
  - `l.Find(1_000_000_000_000)` / `ibcgov.Decision(1_000_000_000_000)` → `panic: strings: negative Repeat count` (contract says *"(Decision{}, false)"*)
  - `l.Due(-100_000_000_000, 1)` → `panic: strings: negative Repeat count` (contract says returns `error`)
  - `l.Cancel(1_000_000_000_000, 1)` → `panic: strings: negative Repeat count` (contract says returns `error`)
  - Contrast: `l.JSON(1_000_000_000_000)` returns `{"entries":[],"next":0}` without panicking.
- **Impact:** Low / Defense-in-Depth — causes unexpected VM panics instead of documented `(Decision{}, false)` / `nil` / `error` returns when callers or off-chain indexers query `ibcgov.Decision(id)` or `Ledger.Get/Find/Due/Cancel` with an arbitrary `int64`.
- **1-Line Fix:** Add the same bounds guard in `Ledger.Get(id int64)`:
  ```go
  func (l *Ledger) Get(id int64) *Decision {
      if id < 1 || id > l.seq {
          return nil
      }
      v := l.all.Get(key(id))
      ...
  ```

### Additional Boundary Precision Noted During Proof
- **`decisions.Expired(made, now)` (`decisions.gno:212`):** Silicon rejected unguarded `(result != nil) == (now - made > Deadline)` because signed `int64` subtraction wraps when `made < 0` and `now` is near `MaxInt64`. With non-negative Unix timestamps (`made >= 0 && now >= 0`), the exact biconditional is verified.

---

## Reproducing All Proofs

```sh
sh examples/aib-ibc/verify.sh /path/to/gno-realms /path/to/gno
# or via environment variables:
AIB_REALMS=/path/to/gno-realms GNOROOT=/path/to/gno sh examples/aib-ibc/verify.sh
```

`verify.sh` checks that `AIB_REALMS` is checked out at the exact pinned commit `60d6e5f6fef1755e22e3b671749a0c76b0f8f68e` and runs `-verify -vacuity` on every target. It fails if any target fails.

---

## Honest Scope & Phase 2 Roadmap

- **External / Sibling Premises:** Client modules in [`speclib/aib/`](./speclib/aib/) model `p/aib/authority/v0` (rules in [`p_authority_v0.spec.gno`](./p_authority_v0.spec.gno), not proved today), `bptree.BPTree`, `avl.Tree`, `ufmt`, `encoding.Uint64ToBigEndian`, `assertProxyRealm` (`upgrade.gno:152-156`), and read-only `coreStore` sibling queries (`store.gno:158-255`). Every assumed premise is printed explicitly by `gnoprove` on `PREMISES` on each run.
- **Re-entrancy Modeling in `r/aib/ibc/core`:** Because `proposals.gno:31` creates a `dao.Executor` closure interface and `client.gno:35` passes a closure to `bptree.Iterate`, gnoprove's sound re-entrancy detector conservatively havocs state across `bptree` calls. That is why post-call `bptree` effects in `admin.gno` and the untrusted branch of `RegisterApp` in `app.gno` are not proved in Phase 1, and why `ApproveApp`, `RejectApp`, `rejectApp`, and `UnpauseApp` are excluded from `app.gno`.
- **Excluded UI Renderer:** `decisions.Ledger.Page()` (pure Markdown renderer using `map[string][]*Decision` inside a closure) is excluded from `p/aib/decisions/v0`.
- **Phase 2 Roadmap:**
  1. **`gno.land/r/aib/ibc/apps/transfer` & `gno.land/p/aib/ibc/ics20/controls/v0`**: requires Gno's built-in `uint256` primitive type support in gnoprove (currently 42 refusals on `uint256`).
  2. **`gno.land/r/aib/ibc/ibcgov/{governor,guardians,rebind}.gno`**: requires modeling dynamic crossing calls (`effect(cur, ...)` / `r.decide(cur)`) and multi-file realm packages.
  3. **`gno.land/p/aib/ibc/lightclient/*`**: Merkle / Ethereum consensus proof verification — strong candidate for gnoprove's Hybrid Viper + Lean 4 backend.
