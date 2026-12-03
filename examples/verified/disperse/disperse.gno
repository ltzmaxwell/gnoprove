// Batch payout / disperse calculation over a slice of amounts:
// proves non-negative sum with zero 64-bit signed overflow using a range loop
// (no manual index-bound invariant needed).
package disperse

const maxInt64 = 9223372036854775807

// SumBatch sums positive amounts in a slice, rejecting negative entries
// or any cumulative 64-bit signed overflow.
//@ preserves ownsAll(amounts)
//@ ensures   result >= 0
func SumBatch(amounts []int64) int64 {
	var total int64 = 0
	//@ invariant ownsAll(amounts) && len(amounts) == old(len(amounts)) && len(amounts) <= cap(amounts)
	//@ invariant total >= 0 && total <= maxInt64
	for _, amt := range amounts {
		if amt < 0 {
			panic("negative amount")
		}
		if amt > maxInt64-total {
			panic("batch sum overflow")
		}
		total += amt
	}
	return total
}
