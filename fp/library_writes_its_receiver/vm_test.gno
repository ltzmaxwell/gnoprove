package lwir151

import "testing"

func TestLibraryWritesItsReceiver(t *testing.T) {
	if Same("g1", "slug", "title", "body") {
		t.Fatal("got true, want false")
	}
}
