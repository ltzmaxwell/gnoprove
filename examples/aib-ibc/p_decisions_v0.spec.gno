// Sidecar formal specification for gno.land/p/aib/decisions/v0
// (unmodified All in Bits IBC decision ledger package, allinbits/gno-realms@60d6e5f).
//
// Proves Tier 1 governance-ledger invariants across all 24 core functions
// (excluding only the pure Markdown renderer Ledger.Page):
//   - DAOGoverns: exact one-way yield rule (governor == "" || yielded != 0)
//   - Decision.Copy: copies every scalar field while strictly stripping Params = nil
//     so internal realm pointers can never escape to foreign realms
//   - Decision.Pending / Queued / State: exact mutually exclusive 4-state machine
//     ("cancelled", "spent", "applied", "pending") with priority ordering
//   - Ledger.Record: strictly monotonic ID sequence (l.seq == old(l.seq) + 1),
//     fresh pending Decision stored under decKey(l.seq), all other decisions preserved
//   - Ledger.Get / Find: exact lookup from l.all; Find strips Params
//   - Ledger.Last / Size: exact sequence and tree-size reads
//   - Ledger.Apply / Spend: exact state transitions (Applied = now / Spent = true)
//   - Ledger.Cancel: rejects missing or non-pending decisions; marks pending cancelled
//   - Ledger.Due: enforces BOTH pending state AND timelock (now >= d.Due)
//   - Expired: exact 14-day proposal deadline check (now - made > Deadline)
//   - JSON: past-the-end guard (from > l.seq ==> empty JSON page)
package decisions

// @ use "avl/objects" Decision
// @ use "aib/avl_decisions"
// @ use "aib/jsonmd"
// @ use "std/strconv"
// @ use "std/strings"

/*@
pure func decKey(id int64) string {
  strings.Repeat("0", 12 - len(strconv.FormatInt(id, 10))) + strconv.FormatInt(id, 10)
}

predicate DecMem(d *Decision) {
  d != nil &&
  acc(d.ID) && acc(d.Kind) && acc(d.Text) && acc(d.Params) &&
  acc(d.Made) && acc(d.Recorded) && acc(d.Due) &&
  acc(d.Applied) && acc(d.Cancelled) && acc(d.Spent) && acc(d.Note)
}
@*/

// @ ensures result == (governor == "" || yielded != 0)
func DAOGoverns(governor address, yielded int64) bool

// @ ensures len(result) > 0
func GovernorLine(governor address, yielded int64) string

// @ ensures len(result) > 0
func GovernorJSON(governor address, yielded int64) string

// @ requires d != nil && acc(d.ID, 1/2) && acc(d.Kind, 1/2) && acc(d.Text, 1/2) && acc(d.Params, 1/2) && acc(d.Made, 1/2) && acc(d.Recorded, 1/2) && acc(d.Due, 1/2) && acc(d.Applied, 1/2) && acc(d.Cancelled, 1/2) && acc(d.Spent, 1/2) && acc(d.Note, 1/2)
// @ ensures  acc(d.ID, 1/2) && acc(d.Kind, 1/2) && acc(d.Text, 1/2) && acc(d.Params, 1/2) && acc(d.Made, 1/2) && acc(d.Recorded, 1/2) && acc(d.Due, 1/2) && acc(d.Applied, 1/2) && acc(d.Cancelled, 1/2) && acc(d.Spent, 1/2) && acc(d.Note, 1/2)
// @ ensures  result.ID == d.ID && result.Kind == d.Kind && result.Text == d.Text
// @ ensures  result.Params == nil
// @ ensures  result.Made == d.Made && result.Recorded == d.Recorded && result.Due == d.Due
// @ ensures  result.Applied == d.Applied && result.Cancelled == d.Cancelled && result.Spent == d.Spent && result.Note == d.Note
func (d *Decision) Copy() Decision

// @ requires d != nil && acc(d.Applied, 1/2) && acc(d.Cancelled, 1/2) && acc(d.Spent, 1/2)
// @ ensures  acc(d.Applied, 1/2) && acc(d.Cancelled, 1/2) && acc(d.Spent, 1/2)
// @ ensures  result == (d.Applied == 0 && d.Cancelled == 0 && !d.Spent)
func (d *Decision) Pending() bool

// @ requires d != nil && acc(d.Applied, 1/2) && acc(d.Cancelled, 1/2) && acc(d.Spent, 1/2) && acc(d.Due, 1/2) && acc(d.Recorded, 1/2)
// @ ensures  acc(d.Applied, 1/2) && acc(d.Cancelled, 1/2) && acc(d.Spent, 1/2) && acc(d.Due, 1/2) && acc(d.Recorded, 1/2)
// @ ensures  result == (d.Applied == 0 && d.Cancelled == 0 && !d.Spent && d.Due > d.Recorded)
func (d *Decision) Queued() bool

// @ requires d != nil && acc(d.Applied, 1/2) && acc(d.Cancelled, 1/2) && acc(d.Spent, 1/2)
// @ ensures  acc(d.Applied, 1/2) && acc(d.Cancelled, 1/2) && acc(d.Spent, 1/2)
// @ ensures  d.Cancelled != 0 ==> result == "cancelled"
// @ ensures  d.Cancelled == 0 && d.Spent ==> result == "spent"
// @ ensures  d.Cancelled == 0 && !d.Spent && d.Applied != 0 ==> result == "applied"
// @ ensures  d.Cancelled == 0 && !d.Spent && d.Applied == 0 ==> result == "pending"
// @ ensures  (result == "pending") == (d.Applied == 0 && d.Cancelled == 0 && !d.Spent)
func (d *Decision) State() string

// @ ensures result == decKey(id)
func key(id int64) string

// @ requires l != nil && acc(l.seq) && l.seq < 9223372036854775807 && acc(l.all, 1/2) && l.all != nil && acc(DecTree(l.all))
// @ ensures  acc(l.seq) && acc(l.all, 1/2) && l.all != nil && acc(DecTree(l.all))
// @ ensures  l.seq == old(l.seq) + 1
// @ ensures  result != nil && acc(result.ID) && acc(result.Kind) && acc(result.Text) && acc(result.Params) && acc(result.Made) && acc(result.Recorded) && acc(result.Due) && acc(result.Applied) && acc(result.Cancelled) && acc(result.Spent) && acc(result.Note)
// @ ensures  result.ID == l.seq && result.Kind == kind && result.Text == text && result.Made == made && result.Recorded == now && result.Due == due
// @ ensures  result.Applied == 0 && result.Cancelled == 0 && !result.Spent && result.Note == ""
// @ ensures  decHas(l.all, decKey(l.seq)) && decObj(l.all, decKey(l.seq)) == result
// @ ensures  forall j string :: {decObj(l.all, j)} j != decKey(l.seq) ==> decHas(l.all, j) == old(decHas(l.all, j)) && decObj(l.all, j) == old(decObj(l.all, j))
func (l *Ledger) Record(kind, text string, params any, made, now, due int64) *Decision

// @ requires l != nil && acc(l.all, 1/4) && l.all != nil && acc(DecTree(l.all), 1/4)
// @ ensures  acc(l.all, 1/4) && l.all != nil && acc(DecTree(l.all), 1/4)
// @ ensures  result == decObj(l.all, decKey(id))
func (l *Ledger) Get(id int64) *Decision

// @ requires l != nil && acc(l.all, 1/2) && l.all != nil && acc(DecTree(l.all), 1/2)
// @ requires decHas(l.all, decKey(id)) ==> acc(decObj(l.all, decKey(id)).ID, 1/2) && acc(decObj(l.all, decKey(id)).Kind, 1/2) && acc(decObj(l.all, decKey(id)).Text, 1/2) && acc(decObj(l.all, decKey(id)).Params, 1/2) && acc(decObj(l.all, decKey(id)).Made, 1/2) && acc(decObj(l.all, decKey(id)).Recorded, 1/2) && acc(decObj(l.all, decKey(id)).Due, 1/2) && acc(decObj(l.all, decKey(id)).Applied, 1/2) && acc(decObj(l.all, decKey(id)).Cancelled, 1/2) && acc(decObj(l.all, decKey(id)).Spent, 1/2) && acc(decObj(l.all, decKey(id)).Note, 1/2)
// @ ensures  acc(l.all, 1/2) && l.all != nil && acc(DecTree(l.all), 1/2)
// @ ensures  decHas(l.all, decKey(id)) ==> acc(decObj(l.all, decKey(id)).ID, 1/2) && acc(decObj(l.all, decKey(id)).Kind, 1/2) && acc(decObj(l.all, decKey(id)).Text, 1/2) && acc(decObj(l.all, decKey(id)).Params, 1/2) && acc(decObj(l.all, decKey(id)).Made, 1/2) && acc(decObj(l.all, decKey(id)).Recorded, 1/2) && acc(decObj(l.all, decKey(id)).Due, 1/2) && acc(decObj(l.all, decKey(id)).Applied, 1/2) && acc(decObj(l.all, decKey(id)).Cancelled, 1/2) && acc(decObj(l.all, decKey(id)).Spent, 1/2) && acc(decObj(l.all, decKey(id)).Note, 1/2)
// @ ensures  res1 == decHas(l.all, decKey(id))
// @ ensures  res1 ==> res0.Params == nil
func (l *Ledger) Find(id int64) (Decision, bool)

// @ requires l != nil && acc(l.seq, 1/2)
// @ ensures  acc(l.seq, 1/2) && result == l.seq
func (l *Ledger) Last() int64

// @ requires l != nil && acc(l.all, 1/2) && l.all != nil && acc(DecTree(l.all), 1/2)
// @ ensures  acc(l.all, 1/2) && l.all != nil && acc(DecTree(l.all), 1/2)
// @ ensures  result == decSize(l.all) && result >= 0
func (l *Ledger) Size() int

// @ requires l != nil && d != nil && acc(d.Applied) && acc(d.Note)
// @ ensures  acc(d.Applied) && acc(d.Note)
// @ ensures  d.Applied == now
// @ ensures  note != "" ==> d.Note == note
// @ ensures  note == "" ==> d.Note == old(d.Note)
func (l *Ledger) Apply(d *Decision, now int64, note string)

// @ requires l != nil && d != nil && acc(d.Spent) && acc(d.Note)
// @ ensures  acc(d.Spent) && acc(d.Note)
// @ ensures  d.Spent && d.Note == note
func (l *Ledger) Spend(d *Decision, note string)

// @ requires l != nil && acc(l.all, 1/2) && l.all != nil && acc(DecTree(l.all), 1/2)
// @ requires decHas(l.all, decKey(id)) ==> acc(decObj(l.all, decKey(id)).Applied, 3/4) && acc(decObj(l.all, decKey(id)).Cancelled) && acc(decObj(l.all, decKey(id)).Spent, 3/4)
// @ ensures  acc(l.all, 1/2) && l.all != nil && acc(DecTree(l.all), 1/2)
// @ ensures  decHas(l.all, decKey(id)) ==> acc(decObj(l.all, decKey(id)).Applied, 3/4) && acc(decObj(l.all, decKey(id)).Cancelled) && acc(decObj(l.all, decKey(id)).Spent, 3/4)
// @ ensures  res1 == nil ==> decHas(l.all, decKey(id)) && old(decHas(l.all, decKey(id))) && res0 == decObj(l.all, decKey(id)) && old(decObj(l.all, decKey(id)).Applied) == 0 && old(decObj(l.all, decKey(id)).Cancelled) == 0 && !old(decObj(l.all, decKey(id)).Spent) && res0.Cancelled == now
// @ ensures  res1 != nil ==> res0 == nil && (decHas(l.all, decKey(id)) && old(decHas(l.all, decKey(id))) ==> decObj(l.all, decKey(id)).Cancelled == old(decObj(l.all, decKey(id)).Cancelled))
func (l *Ledger) Cancel(id, now int64) (*Decision, error)

// @ requires l != nil && acc(l.all, 1/2) && l.all != nil && acc(DecTree(l.all), 1/2)
// @ requires decHas(l.all, decKey(id)) ==> acc(decObj(l.all, decKey(id)).Applied, 3/4) && acc(decObj(l.all, decKey(id)).Cancelled, 3/4) && acc(decObj(l.all, decKey(id)).Spent, 3/4) && acc(decObj(l.all, decKey(id)).Due, 3/4)
// @ ensures  acc(l.all, 1/2) && l.all != nil && acc(DecTree(l.all), 1/2)
// @ ensures  decHas(l.all, decKey(id)) ==> acc(decObj(l.all, decKey(id)).Applied, 3/4) && acc(decObj(l.all, decKey(id)).Cancelled, 3/4) && acc(decObj(l.all, decKey(id)).Spent, 3/4) && acc(decObj(l.all, decKey(id)).Due, 3/4)
// @ ensures  res1 == nil ==> decHas(l.all, decKey(id)) && res0 == decObj(l.all, decKey(id)) && res0.Applied == 0 && res0.Cancelled == 0 && !res0.Spent && now >= res0.Due
// @ ensures  res1 != nil ==> res0 == nil
func (l *Ledger) Due(id, now int64) (*Decision, error)

/*@
contract EachCb(d *Decision) bool
  requires d != nil
  ensures  true
@*/

// @ requires l != nil && acc(l.all, 1/2) && l.all != nil && acc(DecTree(l.all), 1/2)
// @ requires fn is EachCb
// @ ensures  acc(l.all, 1/2) && l.all != nil && acc(DecTree(l.all), 1/2)
func (l *Ledger) Each(fn func(d *Decision) bool)

// @ requires made >= 0 && now >= 0
// @ ensures  (result != nil) == (now - made > Deadline)
func Expired(made, now int64) error

// @ ensures len(result) > 0
func itoa(n int64) string

// @ ensures len(result) > 0
func Clocks() string

// @ ensures len(result) > 0
func ClocksJSON() string

// @ requires d != nil && acc(d.ID, 1/2) && acc(d.Text, 1/2) && acc(d.Recorded, 1/2) && acc(d.Due, 1/2) && acc(d.Applied, 1/2) && acc(d.Cancelled, 1/2) && acc(d.Spent, 1/2) && acc(d.Note, 1/2)
// @ ensures  acc(d.ID, 1/2) && acc(d.Text, 1/2) && acc(d.Recorded, 1/2) && acc(d.Due, 1/2) && acc(d.Applied, 1/2) && acc(d.Cancelled, 1/2) && acc(d.Spent, 1/2) && acc(d.Note, 1/2)
// @ ensures  len(result) > 0
func line(d *Decision) string

// @ requires l != nil && acc(l.seq, 1/2) && acc(l.all, 1/2) && l.all != nil && acc(DecTree(l.all), 1/2)
// @ ensures  acc(l.seq, 1/2) && acc(l.all, 1/2) && l.all != nil && acc(DecTree(l.all), 1/2)
// @ ensures  len(result) > 0
// @ ensures  from > l.seq ==> result == "{\"entries\":[],\"next\":0}"
func (l *Ledger) JSON(from int64) string
