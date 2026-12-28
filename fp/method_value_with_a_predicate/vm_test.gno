package mvwp176

import (
	"testing"
)

func TestMethodValueWithAPredicate(t *testing.T) {
	if got := R(); got != 5 {
		t.Fatal("got", got, "want", 5)
	}
}
