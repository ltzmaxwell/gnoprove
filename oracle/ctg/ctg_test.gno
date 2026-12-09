package ctgoracle

import (
	"testing"

	"gno.land/p/leon/ctg/v0"
)

func TestCTGContracts(t *testing.T) {
	// assume func ctg.ConvertAnyToGno(addr string) (address, error)
	//   ensures result1 == nil ==> len(result0.String()) > 0
	if a, err := ctg.ConvertAnyToGno("cosmos1jg8mtutu9khhfwc4nxmuhcpftf0pajdh6svrgs"); err != nil || len(a.String()) == 0 {
		t.Fatalf("ConvertAnyToGno failed: %q, %v", a, err)
	}
}
