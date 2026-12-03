package f09

import "testing"

type writer struct{}

func (writer) M(p *T) { p.X = 7 }

func TestFSeesCalleeWrite(t *testing.T) {
	if got := F(writer{}); got != 7 {
		t.Fatal("F returned", got, "want 7")
	}
}
