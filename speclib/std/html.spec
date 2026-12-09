// The html package's string escaping functions. Every clause is restated in
// oracle/html and run on the VM.

assume pure func html.EscapeString(s string) string
  ensures len(result) >= len(s)
  ensures s == "" ==> result == ""

assume pure func html.UnescapeString(s string) string
  ensures len(result) <= len(s)
  ensures s == "" ==> result == ""
