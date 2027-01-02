package roar

import "testing"

func TestFIsTwelve(t *testing.T) {
	if got := F(); got != 12 {
		t.Fatal("F returned", got, "want 12")
	}
}
