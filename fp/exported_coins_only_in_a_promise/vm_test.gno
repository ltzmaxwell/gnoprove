package exportedcoinsonlyinapromise

import (
	"testing"

	"gno.land/p/demo/num"
)

func TestVM(cur realm, t *testing.T) {
	F(cross(cur), num.W{&Fee[0].Amount})
	if got := Fee.AmountOf("ugnot"); got != 7 {
		t.Errorf("Fee = %d, want 7", got)
	}
}
