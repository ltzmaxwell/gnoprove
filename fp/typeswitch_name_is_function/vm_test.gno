package typeswitch_name_is_function

import "testing"

func TestVM(t *testing.T) {
	if !F((func() int)(nil), false) {
		t.Fatal("the promise holds here")
	}
}
