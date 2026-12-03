package paths2

import "testing"

func TestMapKeyUsesTwoKeys(t *testing.T) {
	if MapKey() {
		t.Fatal("MapKey returned true; an interface key boxes the pointer's tag")
	}
}
