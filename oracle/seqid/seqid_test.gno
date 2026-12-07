package seqidoracle

import (
	"testing"

	"gno.land/p/nt/seqid/v0"
)

func TestSeqIDContracts(t *testing.T) {
	ids := []seqid.ID{
		0,
		1,
		42,
		seqid.ID(1<<34 - 1),
		seqid.ID(1 << 34),
		seqid.ID(1<<64 - 1),
	}
	for _, id := range ids {
		// assume pure func (i seqid.ID) String() string
		//   ensures len(result) == 7 || len(result) == 13
		if s := id.String(); len(s) != 7 && len(s) != 13 {
			t.Fatalf("ID(%d).String() = %q (len %d), want 7 or 13", id, s, len(s))
		}
		// assume pure func (i seqid.ID) Binary() string
		//   ensures len(result) == 8
		if b := id.Binary(); len(b) != 8 {
			t.Fatalf("ID(%d).Binary() len = %d, want 8", id, len(b))
		}
	}
}
