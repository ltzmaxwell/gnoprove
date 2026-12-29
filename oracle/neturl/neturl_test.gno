package neturloracle

import (
	"net/url"
	"testing"
)

// What `mutates` is for: Add writes where the value list has room.
func TestAddWritesInPlace(t *testing.T) {
	arr := []string{"a", "b"}
	v := url.Values{"k": arr[:1]}
	v.Add("k", "z")
	if arr[1] != "z" {
		t.Fatal("Add copied the value list")
	}
}

func TestValuesEncodeClause(t *testing.T) {
	u, err := url.Parse("https://gno.land/r/demo?k=v")
	if err != nil {
		t.Fatal(err)
	}
	// assume func (u *url.URL) Query() url.Values
	//   requires u != nil
	//   ensures  result != nil && acc(result)
	if q := u.Query(); q == nil {
		t.Error("Query returned nil")
	}
	// assume func (u *url.URL) String() string
	//   requires u != nil
	//   ensures  len(result) >= 0
	if s := u.String(); len(s) < 0 {
		t.Error("URL.String negative len")
	}
	v := url.Values{}
	// assume func (v url.Values) Add(key string, value string)
	//   mutates
	//   requires v != nil && acc(v)
	//   ensures  acc(v)
	if func() bool { v.Add("k", "v"); return v.Get("k") != "v" }() {
		t.Error("Add did not store key")
	}
	// assume func (v url.Values) Set(key string, value string)
	//   requires v != nil && acc(v)
	//   ensures  acc(v)
	if func() bool { v.Set("k", "v2"); return v.Get("k") != "v2" }() {
		t.Error("Set did not overwrite key")
	}
	// assume func (v url.Values) Del(key string)
	//   requires v != nil && acc(v)
	//   ensures  acc(v)
	if func() bool { v.Del("k"); return v.Get("k") != "" }() {
		t.Error("Del did not remove key")
	}
	v.Add("k", "v")
	// assume func (v url.Values) Get(key string) string
	//   ensures len(result) >= 0
	if got := v.Get("k"); len(got) < 0 {
		t.Error("Get negative len")
	}
	// assume func (v url.Values) Encode() string
	//   ensures len(result) >= 0
	if got := v.Encode(); len(got) < 0 {
		t.Error("Encode negative len")
	}
	// assume pure func url.QueryEscape(s string) string
	//   ensures len(result) >= len(s)
	if got := url.QueryEscape("a b"); len(got) < len("a b") {
		t.Error("QueryEscape shorter than input")
	}
}
