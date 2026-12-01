// What a proof of r/gnoland/blog takes on trust: p/gnoland/blog's NewPost
// refuses an empty slug, title or body (title and body after TrimSpace), and
// the realm's checkErr (util.gno, a sibling file a single-file proof does not
// read) panics on a non-nil error. Every clause here is a premise; the oracle
// (oracle/blog) runs both on the VM, checkErr from a verbatim util.gno.

assume func (b *blog.Blog) NewPost(publisher address, slug string, title string, body string, pubDate string, authors any, tags any) error
  ensures result == nil ==> slug != "" && title != "" && body != ""

assume func checkErr(err error)
  ensures err == nil
