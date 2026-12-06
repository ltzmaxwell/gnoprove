package seqid

// @ use "cford32/compact"

// @ requires i != nil && acc(*i)
// @ ensures  acc(*i)
// @ ensures  old(*i) < maxID ==> *i == old(*i) + 1 && res0 == *i && res1
// @ ensures  old(*i) == maxID ==> *i == old(*i) && res0 == 0 && !res1
func (i *ID) TryNext() (ID, bool)

// @ requires i != nil && acc(*i)
// @ ensures  acc(*i)
// @ ensures  old(*i) < maxID && *i == old(*i) + 1 && result == *i
func (i *ID) Next() ID

// @ ensures len(result) >= 7
func (i ID) String() string

// @ ensures len(b) != 8 ==> res0 == 0 && !res1
// @ ensures len(b) == 8 ==> res1
func FromBinary(b string) (ID, bool)
