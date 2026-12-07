package crossrealm_d

// @ ensures counter == 100
func init()

// @ ensures counter == n
func SetCounter(n int)

// @ ensures counter == n
func SetCounterCrossing(cur realm, n int)

// @ ensures result == counter
func GetCounter(cur realm) int

// @ requires counter >= -4611686018427387904 && counter <= 4611686018427387903
// @ ensures  counter == old(counter) * 2 && result == counter
func DoubleCounter(cur realm) int

// @ requires owned(bz) && ownsAll(bz) && len(bz) >= 1 && len(bz) <= cap(bz)
// @ ensures  ownsAll(bz) && len(bz) == old(len(bz)) && len(bz) >= 1 && len(bz) <= cap(bz) && bz[0] == 255
func MutateBytes(bz []byte)
