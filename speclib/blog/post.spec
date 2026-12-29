// What a proof of r/gnoland/blog takes on trust: p/gnoland/blog's NewPost
// writes b and refuses an empty slug, title or body (title and body after TrimSpace).
// Every clause here is a premise; oracle/blog runs NewPost on the VM.

assume func (b *blog.Blog) NewPost(publisher address, slug string, title string, body string, pubDate string, authors any, tags any) error
  mutates
  ensures result == nil ==> slug != "" && title != "" && body != ""
