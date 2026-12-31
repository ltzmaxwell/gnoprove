package predwalk

import "testing"

type writer struct{}

func (writer) Run() { Get().N = 5 }

func TestF(t *testing.T) {
	if got := F(writer{}); got != 5 {
		t.Fatal("got", got, "want 5")
	}
}
