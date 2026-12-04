// Excerpt from gno.land/p/nt/checkpoint/v0/checkpoint.gno (History.Add).
//
// Bug: Exported History.Add(height, delta) computes `h.Latest() + delta` with
// no overflow check (unlike votes.gno's addChecked), silently wrapping
// MaxInt64 + 1 to MinInt64 (-9223372036854775808).
//
// Run:
//   gnoprove -check-overflow -verify -vacuity examples/annotated/02_checkpoint_add.gno
package checkpoint_showcase

const (
	maxInt64 = 9223372036854775807
	minInt64 = -9223372036854775808
)

// AddBuggy is the verbatim arithmetic of History.Add: `next := latest + delta`.
// Under -check-overflow, Silicon flags the unchecked int64 addition.
func AddBuggy(latest, delta int64) int64 {
	next := latest + delta
	return next
}

// AddFixed checks signed int64 bounds before adding (matching votes.gno's addChecked).
func AddFixed(latest, delta int64) (int64, bool) {
	if delta > 0 && latest > maxInt64-delta {
		return latest, false
	}
	if delta < 0 && latest < minInt64-delta {
		return latest, false
	}
	return latest + delta, true
}
