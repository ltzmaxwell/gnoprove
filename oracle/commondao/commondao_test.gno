package commondao

import (
	"testing"

	"gno.land/p/nt/commondao/v0"
)

var addrs = []address{"g1a", "g1b", "g1c"}

func TestClausesHoldOnTheMachine(t *testing.T) {
	for _, id := range []uint64{0, 1, 42} {
		dao := commondao.New(commondao.WithID(id), commondao.WithCouncilMember("g1a"))
		// assume pure func (dao commondao.CommonDAO) ID() uint64
		//   ensures result == dao.id
		if got := dao.ID(); got != id {
			t.Errorf("ID() = %d, built WithID(%d)", got, id)
		}
		for round := 0; round < 2; round++ {
			if round == 1 {
				dao.UpdateCouncil([]address{"g1b"}, []address{"g1a"})
			}
			want := map[address]bool{"g1a": round == 0, "g1b": round == 1}
			// assume func (dao commondao.CommonDAO) Council() *addrset.ReadonlySet
			//   ensures acc(result.set, wildcard) && result.set == dao.council
			if v := dao.Council(); v == nil || v.Size() != 1 {
				t.Errorf("Council() view of a one-member council: %v", v)
			}
			v := dao.Council()
			for _, a := range addrs {
				// assume pure func (r addrset.ReadonlySet) Has(addr address) bool
				//   requires acc(ASet(r.set), wildcard)
				//   ensures  result == amember(r.set, addr)
				if v.Has(a) != want[a] {
					t.Errorf("round %d: Has(%q) = %v", round, a, v.Has(a))
				}
			}
			// The view reads the live set: one taken before a change sees it.
			if round == 0 {
				dao.UpdateCouncil([]address{"g1c"}, nil)
				if !v.Has("g1c") {
					t.Error("a Council view is a copy, not the DAO's set")
				}
				dao.UpdateCouncil(nil, []address{"g1c"})
			}
		}
	}
}
