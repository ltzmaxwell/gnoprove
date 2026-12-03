package b

import "testing"

func TestAppIsThree(t *testing.T) {
	if got := App(); got != 3 {
		t.Fatal("App returned", got, "want 3")
	}
}
