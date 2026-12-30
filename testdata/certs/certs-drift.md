# testdata/certs drift (T312, against main after T310)

Re-checked 2026-11-28 with `gnoprove -recheck` and the pinned Silicon image
`ghcr.io/viperproject/gobra@sha256:866c80ba6435841e106896f414a4a38cda71e4bb85de25e9bd00bc2d718843f4`.
Each line below names the certificate, the field that differs, its committed
value and the value now, and the one-line cause. A line here means the drift is
not rewrite-safe (a verdict, vacuity, reentrancy, read, or translation change),
so the committed certificate stands as the record of what was proved.

access-accesscontrol translation PARTIAL (7 proved) → TRANSLATION FAILED — current translator refuses an opaque call through slice/map elements (line 201); the cert predates that refusal.
access-poa reentrancy [] → [(*PoA).AddValidator, (*PoA).IsValidator: acc(p.PoA_validators)] — the model now records what an exported call may reach; still PARTIAL.
commondao-realm verdict PARTIAL → FAILED — reentrancy now populated (Invite and others) and vacuity PASS/PASS → VACUOUS/VACUOUS, so a contract that held under the old model fails under the havoc model.
dao-govdao translation PARTIAL (24 proved) → TRANSLATION FAILED — current translator refuses an opaque call through slice/map elements (line 47); the cert predates that refusal.
dao-memberstore translation PARTIAL (18 proved) → TRANSLATION FAILED — current translator refuses a contract-less call through a *float64 argument (line 67); the cert predates that refusal.
dao-proxy translation PARTIAL (40 proved) → TRANSLATION FAILED — current translator refuses an opaque call through its Executor argument, a self-referring type (line 59); the cert predates that refusal. Since round 17 its two rules on `allowedDAOs` are refused too: `UpdateRequest` has only exported fields, so a caller can forge one and keep writing the list in it.
dao-treasury translation PARTIAL (10 proved) → TRANSLATION FAILED — current translator refuses calls through an unknown Go type and through slice/map elements (lines 63, 121); the cert predates those refusals.
grc20factory translation PARTIAL (10 proved) → TRANSLATION FAILED — current translator refuses a re-entrant call in a function holding tree instances at half share (line 82); the cert predates that refusal.
grc20reg translation PARTIAL (8 proved) → TRANSLATION FAILED — current translator refuses an opaque call through a foreign object model *gno.land/p/nt/grc20/v0.Token (line 44); the cert predates that refusal.
grc721-ledger translation PARTIAL (15 proved) → TRANSLATION FAILED — current translator refuses an opaque call inside a loop with a quantified invariant, and a contract that grants led.extensions more than whole; the cert predates both refusals.
grc721-tellers translation PARTIAL (35 proved) → TRANSLATION FAILED — current translator refuses an opaque call inside a loop with a quantified invariant (line 350); the cert predates that refusal.
grc721-ledger, grc721-tellers (2026-12-18, `554098c`): the corpus source also moved (frame clauses use same()), so -recheck now stops at SOURCE DIFFERS; run.sh asks the refusal of a fresh translation.
names-namereg translation PARTIAL (12 proved) → TRANSLATION FAILED — current translator refuses an opaque call through reservedSet, a struct struct{} with no encoding (line 82); the cert predates that refusal.
names-preregister verdict PARTIAL → FAILED — reentrancy now records the reach of init's realm re-entry and vacuity PASS/PASS → PASS/NOT-CHECKED.
names-verifier verdict PARTIAL → FAILED — reentrancy now records what calls into gno.land/r/sys/users may reach; a proof that held under the old model no longer does.
ownable-ownable verdict PARTIAL → FAILED — reentrancy now records (*Ownable).DropOwnership and (*Ownable).TransferOwnership: acc(o.Ownable_owner), so the proof fails under the havoc model.
ownable-ownable2step verdict PARTIAL → FAILED — reentrancy now records (*Ownable2Step).DropOwnership and AcceptOwnership on the owner/pendingOwner fields, so the proof fails under the havoc model.
users-store verdict PARTIAL → FAILED — reentrancy now records what realm calls may reach, premises changed, and vacuity PASS/PASS → PASS/NOT-CHECKED.

## Rewritten in T312

These differed only in measures / premise lists / nopanic / version metadata and
were re-issued with the certificate's own `prover.args`; both re-check clean.

- grc721-token: measures and premisesTested changed (nopanic recorded as []); re-check reproduced PARTIAL.
- users-init: measures changed (nopanic recorded as []); re-check reproduced PARTIAL.

## Re-issued 2026-12-17

Same verdict and the same functions proved; only premises tested on the VM,
measures and (grc20-ledger) the recorded `led != nil` requires changed.

- ownable, grc20-ledger, grc20-token, grc721-token: re-check reproduced PARTIAL.
