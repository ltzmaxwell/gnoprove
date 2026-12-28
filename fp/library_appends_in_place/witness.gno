package laip

import "net/url"

// @ use "neturl/values"

// @ ensures result == "b"
func F() string {
	arr := []string{"a", "b"}
	v := url.Values{}
	v["k"] = arr[:1]
	v.Add("k", "z")
	return arr[1]
}
