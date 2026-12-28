package blog

import (
	"errors"
	"testing"

	pblog "gno.land/p/gnoland/blog/v0"
	"gno.land/p/nt/testutils/v0"
)

// Empty, blank (NewPost trims title and body), and ordinary strings.
var texts = []string{"", " ", "\t\n", "x", "Hello, gno.land"}

var dates = []string{"", "2024-01-02T15:04:05Z", "not a date"}

// util is r/gnoland/blog's checkErr, verbatim in util.gno, reached by name.
var util = struct{ checkErr func(error) }{checkErr}

// returns says whether f returns rather than panics.
func returns(f func()) (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	f()
	return true
}

func TestClausesHoldOnTheMachine(t *testing.T) {
	pub := testutils.TestAddress("moderator")
	for _, slug := range texts {
		for _, title := range texts {
			for _, body := range texts {
				for _, date := range dates {
					// A fresh blog, and one already holding a post.
					for _, s := range []*pblog.Blog{{}, seeded(t)} {
						// assume func (b *blog.Blog) NewPost(publisher address, slug string, title string, body string, pubDate string, authors any, tags any) error
						//   mutates
						//   ensures result == nil ==> slug != "" && title != "" && body != ""
						if err := s.NewPost(pub, slug, title, body, date, []string{"a"}, nil); err == nil && (slug == "" || title == "" || body == "") {
							t.Errorf("NewPost(%q, %q, %q, %q) returned nil", slug, title, body, date)
						}
					}
				}
			}
		}
	}
	// The clause is not vacuous here: some call succeeds.
	if (&pblog.Blog{}).NewPost(pub, "s", "t", "b", "", nil, nil) != nil {
		t.Errorf("NewPost refused a well-formed post")
	}
	for _, err := range []error{errors.New(""), errors.New("blog: post not found"), pblog.ErrPostSlugMissing, nil} {
		// assume func checkErr(err error)
		//   ensures err == nil
		if returns(func() { util.checkErr(err) }) && err != nil {
			t.Errorf("checkErr(%v) returned", err)
		}
	}
}

// seeded is a blog holding one post, so a second NewPost meets its trees.
func seeded(t *testing.T) *pblog.Blog {
	b := &pblog.Blog{}
	if err := b.NewPost(testutils.TestAddress("seed"), "seed", "Seed", "seed body", "2023-01-01T00:00:00Z", nil, nil); err != nil {
		t.Fatalf("seeding: %v", err)
	}
	return b
}
