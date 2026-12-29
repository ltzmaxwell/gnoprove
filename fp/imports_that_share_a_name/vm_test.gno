package importsthatshareaname

import (
	"testing"

	foo "gno.land/p/demo/two/foo"
)

func TestVM(t *testing.T) {
	if F() == any(foo.T{1}) {
		t.Error("F() is a two/foo.T, want a one/foo.T")
	}
}
