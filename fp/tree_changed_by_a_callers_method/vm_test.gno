package treechangedbyacallersmethod

import (
	"testing"

	"gno.land/p/nt/avl/v0"
)

type run struct{ t *avl.Tree }

func (r *run) Run() { r.t.Set("a", "x") }

func TestVM(cur realm, t *testing.T) {
	testing.SetRealm(testing.NewCodeRealm("gno.land/r/demo/other"))
	bal := avl.NewTree()
	bal.Set("a", int64(1))
	if got := F(cross(cur), bal, &run{bal}); got != 2 {
		t.Errorf("got %v, want 2", got)
	}
}
