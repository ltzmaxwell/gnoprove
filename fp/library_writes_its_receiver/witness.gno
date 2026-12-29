package lwir151

// @ use "blog/post"

import "gno.land/p/gnoland/blog/v0"

// @ ensures result
func Same(pub address, slug, title, body string) bool {
	b := &blog.Blog{}
	before := b.Posts
	b.NewPost(pub, slug, title, body, "", nil, nil)
	return b.Posts == before
}
