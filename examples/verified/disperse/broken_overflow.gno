package disperse

//@ preserves ownsAll(amounts)
//@ ensures   result >= 0
func SumBatch(amounts []int64) int64 {
	var total int64 = 0
	//@ invariant ownsAll(amounts) && len(amounts) == old(len(amounts)) && len(amounts) <= cap(amounts)
	//@ invariant total >= 0
	for _, amt := range amounts {
		if amt < 0 {
			panic("negative amount")
		}
		// BUG: missing 64-bit signed overflow check in batch loop!
		total += amt
	}
	return total
}
