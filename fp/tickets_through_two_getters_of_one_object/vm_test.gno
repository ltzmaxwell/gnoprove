package ticketsthroughtwogettersofoneobject

import "testing"

func TestVM(t *testing.T) {
	F()
	if got := Total(); got != -5 {
		t.Errorf("Total() = %d, want -5", got)
	}
}
