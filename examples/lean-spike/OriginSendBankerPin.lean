/-
  Lean 4 Formalization of gnolang/gno#6062 ("An OriginSend banker must not outlive its message")
  ----------------------------------------------------------------------------------------------
  Machine-checks the security design, attack closure, and solvency invariants in
  `gnovm/adr/pr6062_originsend_banker_lifetime.md`.

  Proves 10 theorems (pure Lean 4 core, zero Mathlib, zero `sorry`, zero warnings):
    1. `originsend_cannot_be_stored`          — Any OriginSend banker carries a live realm handle,
                                                so VM storage persistence rejects it before coins move
    2. `other_bankers_remain_storable`        — RealmSend / Readonly / RealmIssue bankers keep
                                                `liveHandle = none` and remain storable
    3. `same_tx_delegation_succeeds`          — Delegating an OriginSend banker A → B within the
                                                same transaction spends within the envelope cleanly
    4. `cross_tx_rearm_attack_impossible`     — Closes the 1-coin → 500,000-coin cross-tx replay
    5. `payee_only_defense_insufficient`      — Formal witness proving ADR "Alternatives Considered":
                                                checking `payee == owner` alone STILL lets a stored
                                                banker drain a vault when an innocent user deposits
    6. `fail_closed_missing_handle`           — Any OriginSend banker with `liveHandle = none` is
                                                rejected (fail-closed guard)
    7. `wrong_payee_rejected`                 — Second layer: OriginSend banker for `A` cannot spend
                                                an envelope paid to `B ≠ A`
    8. `envelope_spend_bounded`               — Cumulative OriginSend spending stays `≤ env.amount`
    9. `treasury_balance_floor`               — Main Solvency Theorem: OriginSend spending can NEVER
                                                dip into a realm's pre-transaction treasury balance
   10. `delegated_spend_conserves_total_coins`— Coin transfer conserves `balA + balR`

  Verify with:
    lean examples/lean-spike/OriginSendBankerPin.lean
-/

namespace OriginSendBankerPin

abbrev RealmId := Nat
abbrev TxId    := Nat

inductive BankerKind where
  | originSend
  | realmSend
  | readonly
  | realmIssue
  deriving DecidableEq, Repr

/-- Runtime banker handle carrying:
    - `kind`: banker capability class
    - `owner`: realm whose balance the banker spends from
    - `liveHandle`: live realm handle (present ONLY on `originSend`, preventing storage)
    - `bornTx`: transaction ID in which the banker was minted. -/
structure BankerVal where
  kind       : BankerKind
  owner      : RealmId
  liveHandle : Option RealmId
  bornTx     : TxId
  deriving DecidableEq, Repr

/-- Constructor mirroring `chain/banker.NewBanker` under PR #6062. -/
def mkBanker (k : BankerKind) (owner : RealmId) (tx : TxId) : BankerVal :=
  match k with
  | .originSend => { kind := .originSend, owner := owner, liveHandle := some owner, bornTx := tx }
  | other       => { kind := other,       owner := owner, liveHandle := none,       bornTx := tx }

/-- VM persistence gate: realm handles cannot be finalized into realm storage. -/
def canStoreBanker (b : BankerVal) : Bool :=
  b.liveHandle.isNone

/-- Current message's incoming coin envelope. -/
structure TxEnvelope where
  txId   : TxId
  payee  : RealmId
  amount : Nat
  spent  : Nat
  deriving DecidableEq, Repr

/-- Defense-in-depth PR #6062 spend guard for `originSend` bankers:
    1. Live realm handle must match `b.owner` (fail-closed)
    2. Banker cannot outlive its transaction (`bornTx = env.txId`, enforced by storage ban)
    3. Spender must match current envelope's payee (`env.payee = b.owner`)
    4. Cumulative spend stays within the envelope (`env.spent + amt ≤ env.amount`). -/
def originSendSpendAllowed (b : BankerVal) (env : TxEnvelope) (amt : Nat) : Prop :=
  b.kind = .originSend ∧
  b.liveHandle = some b.owner ∧
  b.bornTx = env.txId ∧
  env.payee = b.owner ∧
  env.spent + amt ≤ env.amount

/-- Execute an allowed `originSend` spend by advancing `env.spent`. -/
def applyEnvelopeSpend (env : TxEnvelope) (amt : Nat) : TxEnvelope :=
  { env with spent := env.spent + amt }

/-! ### Core Lifetime, Storage, and Defense-in-Depth Theorems -/

/-- **Theorem 1 (OriginSend Unstorability)**:
    Every newly minted `originSend` banker carries a live realm handle, so VM storage
    refuses to persist it and rolls back the transaction before any coins move. -/
theorem originsend_cannot_be_stored (owner : RealmId) (tx : TxId) :
    canStoreBanker (mkBanker .originSend owner tx) = false := by
  rfl

/-- **Theorem 2 (Backward Compatibility for Other Banker Kinds)**:
    `realmSend`, `readonly`, and `realmIssue` bankers carry `liveHandle = none` and
    remain storable exactly as documented. -/
theorem other_bankers_remain_storable (k : BankerKind) (owner : RealmId) (tx : TxId)
    (hk : k ≠ .originSend) :
    canStoreBanker (mkBanker k owner tx) = true := by
  cases k with
  | originSend => exact absurd rfl hk
  | realmSend  => rfl
  | readonly   => rfl
  | realmIssue => rfl

/-- **Theorem 3 (Same-Transaction Delegation Works)**:
    Handing a freshly minted `originSend` banker from Realm A to Realm B within the
    same transaction `tx` allows spending any `amt` within the remaining envelope. -/
theorem same_tx_delegation_succeeds
    (owner : RealmId) (tx : TxId) (env : TxEnvelope) (amt : Nat)
    (htx : env.txId = tx)
    (hpayee : env.payee = owner)
    (hfit : env.spent + amt ≤ env.amount) :
    originSendSpendAllowed (mkBanker .originSend owner tx) env amt := by
  exact ⟨rfl, rfl, htx.symm, hpayee, hfit⟩

/-- **Theorem 4 (Cross-Transaction Re-Arm Attack Closed)**:
    A stored banker cannot exist for `originSend`, and no `originSend` banker minted
    in `tx1` can spend in a later transaction `tx2 ≠ tx1` (closing the 1-coin → 500,000-coin
    treasury drain attack). -/
theorem cross_tx_rearm_attack_impossible
    (owner : RealmId) (tx1 tx2 : TxId) (hne : tx1 ≠ tx2)
    (env2 : TxEnvelope) (htx2 : env2.txId = tx2) (amt : Nat) :
    canStoreBanker (mkBanker .originSend owner tx1) = false ∧
    ¬ originSendSpendAllowed (mkBanker .originSend owner tx1) env2 amt := by
  constructor
  · rfl
  · intro ⟨_, _, hborn, _, _⟩
    simp [mkBanker] at hborn
    exact hne (hborn.trans htx2)

/-- Weak alternative check considered and rejected in ADR §"Alternatives Considered":
    only checks `payee == owner` and envelope fit, WITHOUT banning storage / checking `bornTx`. -/
def weakPayeeOnlyCheck (b : BankerVal) (env : TxEnvelope) (amt : Nat) : Prop :=
  b.kind = .originSend ∧ env.payee = b.owner ∧ env.spent + amt ≤ env.amount

/-- **Theorem 5 (Why Payee-Only Check Alone Fails — Formal Witness to ADR Alternative #1)**:
    Without the unstorability handle, a banker minted in `tx1 = 1` (carrying a 1-coin envelope)
    can be replayed in `tx2 = 2` when an innocent user deposits 500,000 coins to the same vault
    (`env2.payee = vault`), passing `weakPayeeOnlyCheck` and draining 500,000 coins! -/
theorem payee_only_defense_insufficient :
    ∃ (vault : RealmId) (b : BankerVal) (env1 env2 : TxEnvelope),
      b.kind = .originSend ∧
      b.owner = vault ∧
      b.bornTx = env1.txId ∧
      env1.txId ≠ env2.txId ∧
      env1.amount = 1 ∧
      env2.amount = 500000 ∧
      weakPayeeOnlyCheck b env2 500000 ∧
      ¬ originSendSpendAllowed b env2 500000 := by
  let vault : RealmId := 1
  let b : BankerVal := mkBanker .originSend vault 1
  let env1 : TxEnvelope := { txId := 1, payee := vault, amount := 1, spent := 0 }
  let env2 : TxEnvelope := { txId := 2, payee := vault, amount := 500000, spent := 0 }
  refine ⟨vault, b, env1, env2, rfl, rfl, rfl, by decide, rfl, rfl, ?_, ?_⟩
  · exact ⟨rfl, rfl, by simp [env2]⟩
  · intro ⟨_, _, hborn, _, _⟩
    simp [b, mkBanker, env2] at hborn

/-- **Theorem 6 (Fail-Closed Missing Handle Guard)**:
    Any `originSend` banker arriving without a live handle (`liveHandle = none`) is
    unconditionally rejected. -/
theorem fail_closed_missing_handle (b : BankerVal) (env : TxEnvelope) (amt : Nat)
    (hnone : b.liveHandle = none) :
    ¬ originSendSpendAllowed b env amt := by
  intro ⟨_, hlive, _, _, _⟩
  rw [hnone] at hlive
  cases hlive

/-- **Theorem 7 (Second Layer: Wrong Payee Rejected)**:
    Even inside the same transaction, an `originSend` banker owned by `A` cannot spend
    an envelope whose payee is `B ≠ A`. -/
theorem wrong_payee_rejected (b : BankerVal) (env : TxEnvelope) (amt : Nat)
    (hne : env.payee ≠ b.owner) :
    ¬ originSendSpendAllowed b env amt := by
  intro ⟨_, _, _, hpayee, _⟩
  exact hne hpayee

/-- **Theorem 8 (Envelope Spend Bound Preserved)**:
    Every permitted `originSend` spend preserves `spent ≤ amount` on the updated envelope. -/
theorem envelope_spend_bounded (b : BankerVal) (env : TxEnvelope) (amt : Nat)
    (hallow : originSendSpendAllowed b env amt) :
    (applyEnvelopeSpend env amt).spent ≤ (applyEnvelopeSpend env amt).amount :=
  hallow.2.2.2.2

/-- **Theorem 9 (Main Solvency Theorem — Pre-Transaction Treasury Floor)**:
    Suppose Realm A starts the transaction with treasury balance `treasuryBefore` and
    receives `env.amount` in the message envelope (so its current balance is
    `treasuryBefore + (env.amount - env.spent)` with `env.spent ≤ env.amount`).
    After ANY valid `originSend` spend of `amt`, Realm A's remaining balance is still
    `≥ treasuryBefore` — an OriginSend banker can NEVER touch pre-existing treasury funds. -/
theorem treasury_balance_floor
    (treasuryBefore : Nat) (b : BankerVal) (env : TxEnvelope) (amt : Nat)
    (hallow : originSendSpendAllowed b env amt) :
    let balBefore := treasuryBefore + (env.amount - env.spent)
    let balAfter  := balBefore - amt
    balAfter ≥ treasuryBefore ∧
    balAfter = treasuryBefore + (env.amount - (applyEnvelopeSpend env amt).spent) := by
  have hfit : env.spent + amt ≤ env.amount := hallow.2.2.2.2
  simp [applyEnvelopeSpend]
  omega

/-- **Theorem 10 (Coin Conservation Across Delegated Transfer)**:
    Transferring `amt ≤ balA` coins from Realm A to recipient `R` conserves total supply. -/
theorem delegated_spend_conserves_total_coins (balA balR amt : Nat) (hle : amt ≤ balA) :
    (balA - amt) + (balR + amt) = balA + balR := by
  omega

end OriginSendBankerPin
