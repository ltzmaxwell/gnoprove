package neturloracle

import (
	"net/url"
	"testing"
)

func TestValuesEncodeClause(t *testing.T) {
	v := url.Values{}
	v.Add("k", "v")
	// assume func (v url.Values) Encode() string
	//   ensures len(result) >= 0
	if got := v.Encode(); len(got) < 0 {
		t.Error("Encode negative len")
	}
}
