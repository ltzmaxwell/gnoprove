// XXX This is only used for testing in ./tests.
// Otherwise this package is deprecated.
// TODO: replace with a package that is supported, and delete this.

// Verbatim from gno.land/p/archive/dom (dom.gno) but for `// @` lines: the
// whole package. Deprecated upstream; a plot, its posts and their comments
// are the state, and every write is a Set on the tree that holds it.

// @ use "avl/objects" Post

package dom

import (
	"strconv"

	"gno.land/p/nt/avl/v0"
)

type Plot struct {
	Name     string
	Posts    avl.Tree // postsCtr -> *Post
	PostsCtr int
}

// @ requires owns(plot.Posts) && owns(plot.PostsCtr)
// @ ensures  owns(plot.Posts) && owns(plot.PostsCtr) && plot.PostsCtr == old(plot.PostsCtr) + 1
func (plot *Plot) AddPost(title string, body string) {
	ctr := plot.PostsCtr
	plot.PostsCtr++
	key := strconv.Itoa(ctr)
	post := &Post{
		Title: title,
		Body:  body,
	}
	plot.Posts.Set(key, post)
}

// @ requires reads(plot.Name) && reads(plot.Posts)
// @ ensures  reads(plot.Name) && reads(plot.Posts) && unchanged(plot.Name) && unchanged(plot.Posts)
// @ ensures  len(result) > 0
func (plot *Plot) String() string {
	str := "# [plot] " + plot.Name + "\n"
	if plot.Posts.Size() > 0 {
		plot.Posts.Iterate("", "", func(key string, value any) bool {
			str += "\n"
			str += value.(*Post).String()
			return false
		})
	}
	return str
}

type Post struct {
	Title    string
	Body     string
	Comments avl.Tree
}

// @ requires reads(post.Title) && reads(post.Body) && reads(post.Comments)
// @ ensures  reads(post.Title) && reads(post.Body) && reads(post.Comments)
// @ ensures  unchanged(post.Title) && unchanged(post.Body) && unchanged(post.Comments)
func (post *Post) String() string {
	str := "## " + post.Title + "\n"
	str += ""
	str += post.Body
	if post.Comments.Size() > 0 {
		post.Comments.Iterate("", "", func(key string, value any) bool {
			str += "\n"
			str += value.(*Comment).String()
			return false
		})
	}
	return str
}

type Comment struct {
	Creator string
	Body    string
}

// @ ensures result == cmm.Body + " - @" + cmm.Creator + "\n"
func (cmm Comment) String() string {
	return cmm.Body + " - @" + cmm.Creator + "\n"
}
