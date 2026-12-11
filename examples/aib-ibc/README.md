# Formal Verification of All in Bits IBC v2 & Governance Realms (`allinbits/gno-realms`)

Machine-checked **Phase 1 formal verification** of All in Bits' official Gno IBC v2 core, governance, and security-gate packages from [`allinbits/gno-realms`](https://github.com/allinbits/gno-realms) (pinned at commit `60d6e5f6fef1755e22e3b671749a0c76b0f8f68e`) using **Viper Silicon + Z3** via out-of-band `-spec` sidecars — **zero bytes of `allinbits/gno-realms`'s production `.gno` files were modified**.

---

## Summary of Phase 1 Verified Packages

| Target Package / File | Functions Proved (Verified / Source) | Verifier Status | Mutation Kill Rate (`-mutate`) | Key Security Properties Proved (Tier 1 Functional & Access Control) |
|---|---|---|---|---|
| `gno.land/p/aib/authority/v0` | **7 / 7** source (**7** ann / **8** Viper methods incl. `lit1`) | **VERIFIED** (Silicon + `-vacuity` + `-strict-ai`) | **71.4%** (10 / 14 killed; **100%** of `New` / `AddMember` / `RemoveMember` guards) | **Non-empty authority invariant (`asize >= 1`)** across every constructor and mutator (impossible to remove last member and lock out admin); `New` always installs `GovDAOPath`; one-way `bootstrapped` latch; caller membership enforcement on `Assert`, `AddMember`, `RemoveMember`; non-interference on all other members |
| `gno.land/p/aib/decisions/v0` | **24 / 25** core source (**24** ann / **26** Viper methods incl. `lit1`, `lit3`; excludes `Ledger.Page` Markdown renderer) | **VERIFIED** (Silicon + `-vacuity` + `-strict-ai`) | — | **`Decision.Copy` strictly strips `Params = nil`** so internal realm pointers never escape; mutually exclusive 4-state machine (`cancelled`/`spent`/`applied`/`pending`); strictly monotonic `Ledger.Record` sequence (`l.seq == old(l.seq) + 1`); **`Ledger.Due` enforces both pending state and 7-day timelock (`now >= d.Due`)**; `Ledger.Cancel` rejects missing/non-pending decisions; `Expired` 14-day deadline (`now - made > Deadline` for non-negative clocks); `DAOGoverns` yield predicate. **Also uncovered a real GnoVM-confirmed panic bug in `Ledger.Get/Find/Due/Cancel` (see below).** |
| `gno.land/p/aib/ibc/host/v0/packet_key.gno` | **6 / 6** source (**6** ann / **6** Viper methods) | **VERIFIED** (Silicon + `-vacuity` + `-strict-ai`) | N/A (0 branch/guard mutations) | **ICS-024 key-space domain separation**: exact lengths (`len(clientID)+1` for prefixes, `len(clientID)+9` for full keys) and pairwise-distinct domain tag bytes (`PacketCommitmentBasePrefix=1`, `PacketReceiptBasePrefix=2`, `PacketAcknowledgementBasePrefix=3`) at `view(result)[len(clientID)]`, guaranteeing commitments, receipts, and acknowledgements can never collide |
| `gno.land/r/aib/ibc/core/admin.gno` | **23 / 23** source (**23** ann / **24** Viper methods incl. `lit1`) | **VERIFIED** (Silicon + `-vacuity` + `-strict-ai`) | **64.0%** (16 / 25 killed; **100%** of governance, authority, pause, and client-retirement bypasses) | **`assertGovernance` strictly enforces `cur.Previous().PkgPath() == IBCGovPath`**; all loosening gates (`AddAuthorityMember`, `RemoveAuthorityMember`, `AddRelayer`, `RemoveRelayer`, `Unpause`, `RetireClient`, `RetireClientPort`) exclusively callable by `IBCGovPath`; **`RemoveAuthorityMember` forbids removing `IBCGovPath`** while preserving `IBCGovPath` membership and `paused`; `Pause`/`pause` gated by `auth.Assert`; write-once client & client-port retirement (`RetireClient`/`RetireClientPort` verify client exists and is not already retired); `ensureAuthorizedRelayer` / `ensureRelayerFor` bind to `originCaller()` |
| `gno.land/r/aib/ibc/core/app.gno` | **8 / 12** core source (**8** ann / **8** Viper methods; see Scope) | **VERIFIED** (Silicon + `-vacuity` + `-strict-ai`) | — | **`RegisterApp` rejects user calls (`!cur.Previous().IsUser()`), forbids overwriting any active port (`!old(has(store.routes, portID))`), and activates immediately iff caller is under `gno.land/r/aib/`**; `PauseApp`/`pauseApp` gated by `auth.Assert` and set `store.routes[portID].Paused = true`; `setAppPaused` preserves all other routes; exact `AppPkgPath`, `IsAppPending`, `IsAppPaused`, `pendingKey` |
| `gno.land/r/aib/ibc/core/emit.gno` | **12 / 12** source (**11** ann exported gates + `emitPacketEvent` / **12** Viper methods) | **VERIFIED** (Silicon + `-vacuity` + `-strict-ai`) | — | **Anti-spoofing IBC event gates**: all 11 exported `Emit*` entrypoints (`EmitCreateClient`, `EmitUpdateClient`, `EmitSubmitMisbehaviour`, `EmitUpgradeClient`, `EmitRecoverClient`, `EmitMigrateClient`, `EmitSendPacket`, `EmitRecvPacket`, `EmitAcknowledgePacket`, `EmitTimeoutPacket`, `EmitWriteAck`) enforce `rlm.PkgPath() == corePkgPath` via `assertProxyRealm(0, rlm)`, blocking any foreign realm from forging IBC events under `r/aib/ibc/core` |
| `gno.land/r/aib/ibc/ibcgov/ibcgov.gno` | **9 / 9** source (**8** ann + `now` / **9** Viper methods) | **VERIFIED** (Silicon + `-vacuity` + `-strict-ai`) | — | **`init` enforces user-call deployment and establishes non-empty `governor`**; **`chainHeight() >= 1`** (guarantees `Yield` permanently transitions `yielded` from `0` to `>= 1`); exact `who`, `itoa`, `u64s`; `isIdent` (`1 <= len <= max`) and `isDenom` (`1 <= len <= 128`) length rejection; `splitList` ownership & bounds |

**Totals (Phase 1):** **89** source functions verified (**87** annotated / **93** Viper methods) across **4 packages / 7 files**, with **0 `ensures true`** on verified functions, **0 vacuous contracts**, and **0 `-strict-ai` violations**.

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
GNOROOT=/path/to/gno AIB_REALMS=/path/to/gno-realms sh examples/aib-ibc/verify.sh
```

Every proof runs with `-strict-ai` (forbidding local `assume func`, `raw` clauses, and assumed bodies) and `-vacuity` (proving every contract satisfiable and every verified body reachable).

---

## Honest Scope & Phase 2 Roadmap

- **External / Sibling Premises:** Client modules in [`speclib/aib/`](./speclib/aib/) model `p/aib/authority/v0` (backed by our verified [`p_authority_v0.spec.gno`](./p_authority_v0.spec.gno)), `bptree.BPTree`, `avl.Tree`, `ufmt`, `encoding.Uint64ToBigEndian`, and read-only `coreStore` sibling queries (`store.gno:158-255`). Every assumed premise is printed explicitly by `gnoprove` on each run.
- **Re-entrancy Modeling in `r/aib/ibc/core`:** Because `proposals.gno:31` creates a `dao.Executor` closure interface and `client.gno:35` passes a closure to `bptree.Iterate`, gnoprove's sound re-entrancy detector conservatively havocs state across `bptree` calls. In `admin.gno`, pre-call authorization and write-once retirement checks are proved across re-entry; in `app.gno`, 4 functions (`ApproveApp`, `RejectApp`, `rejectApp`, `UnpauseApp`) cross a sibling-file or `bptree` re-entry boundary in single-file mode and are excluded from the 8-function `-func` check.
- **Excluded UI Renderer:** `decisions.Ledger.Page()` (pure Markdown renderer using `map[string][]*Decision` inside a closure) is excluded from `p/aib/decisions/v0`.
- **Phase 2 Roadmap:**
  1. **`gno.land/r/aib/ibc/apps/transfer` & `gno.land/p/aib/ibc/ics20/controls/v0`**: requires Gno's built-in `uint256` primitive type support in gnoprove (currently 42 refusals on `uint256`).
  2. **`gno.land/r/aib/ibc/ibcgov/{governor,guardians,rebind}.gno`**: requires modeling dynamic crossing calls (`effect(cur, ...)` / `r.decide(cur)`) and multi-file realm packages.
  3. **`gno.land/p/aib/ibc/lightclient/*`**: Merkle / Ethereum consensus proof verification — strong candidate for gnoprove's Hybrid Viper + Lean 4 backend.
