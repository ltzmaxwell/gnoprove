package dlnc

import (
	"testing"
	
	"gno.land/r/gov/dao"
)

func TestDaoListIsNotConstant(cur realm, t *testing.T) {
	set := func() {
		dao.UpdateImpl(cross(cur), dao.NewUpdateRequest(nil, []string{"gno.land/r/demo/other"}))
	}
	if got := Same(set); got != false {
		t.Fatal("got", got, "want", false)
	}
}
