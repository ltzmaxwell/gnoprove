package uob152

import "testing"

func TestUsersOwnBanker(t *testing.T) {
	if Same("g1") {
		t.Fatal("got true, want false")
	}
}
