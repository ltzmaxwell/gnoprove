package blog

// @ use "bptree/map"
// @ use "gov/proposal"
// @ use "std/realm"
// @ use "std/strings"

// @ ensures adminAddr == addr
func AdminSetAdminAddr(_ realm, addr address)

// @ ensures inPause == state
func AdminSetInPause(_ realm, state bool)

// @ requires moderatorList != nil && owns(BTree(moderatorList))
// @ ensures  owns(BTree(moderatorList)) && bstored(moderatorList, addr.String()) == any(true)
func AdminAddModerator(_ realm, addr address)

// @ requires moderatorList != nil && owns(BTree(moderatorList))
// @ ensures  owns(BTree(moderatorList)) && bstored(moderatorList, addr.String()) == any(false)
func AdminRemoveModerator(_ realm, addr address)

// @ ensures true
func NewPostProposalRequest(cur realm, slug, title, body, publicationDate, authors, tags string) dao.ProposalRequest

// @ requires moderatorList != nil && reads(BTree(moderatorList), 1/2)
// @ ensures  reads(BTree(moderatorList), 1/2)
func ModAddPost(_ realm, slug, title, body, publicationDate, authors, tags string)

// @ ensures true
func addPost(caller address, slug, title, body, publicationDate, authors, tags string)

// @ requires moderatorList != nil && reads(BTree(moderatorList), 1/2)
// @ ensures  reads(BTree(moderatorList), 1/2)
func ModEditPost(_ realm, slug, title, body, publicationDate, authors, tags string)

// @ requires moderatorList != nil && reads(BTree(moderatorList), 1/2)
// @ ensures  reads(BTree(moderatorList), 1/2)
func ModRemovePost(_ realm, slug string)

// @ requires moderatorList != nil && reads(BTree(moderatorList), 1/2)
// @ requires commenterList != nil && owns(BTree(commenterList))
// @ ensures  reads(BTree(moderatorList), 1/2)
// @ ensures  owns(BTree(commenterList)) && bstored(commenterList, addr.String()) == any(true)
func ModAddCommenter(_ realm, addr address)

// @ requires moderatorList != nil && reads(BTree(moderatorList), 1/2)
// @ requires commenterList != nil && owns(BTree(commenterList))
// @ ensures  reads(BTree(moderatorList), 1/2)
// @ ensures  owns(BTree(commenterList)) && bstored(commenterList, addr.String()) == any(false)
func ModDelCommenter(_ realm, addr address)

// @ requires moderatorList != nil && reads(BTree(moderatorList), 1/2)
// @ ensures  reads(BTree(moderatorList), 1/2)
func ModDelComment(_ realm, slug string, index int)

// @ ensures result == (addr == adminAddr) && adminAddr == old(adminAddr)
func isAdmin(addr address) bool

// @ requires moderatorList != nil && reads(BTree(moderatorList), 1/4)
// @ ensures  reads(BTree(moderatorList), 1/4)
func isModerator(addr address) bool

// @ requires commenterList != nil && reads(BTree(commenterList), 1/4)
// @ ensures  reads(BTree(commenterList), 1/4)
func isCommenter(addr address) bool

// @ ensures originCaller() == adminAddr && adminAddr == old(adminAddr)
func assertIsAdmin()

// @ requires moderatorList != nil && reads(BTree(moderatorList), 1/2)
// @ ensures  reads(BTree(moderatorList), 1/2) && adminAddr == old(adminAddr)
func assertIsModerator()

// @ requires moderatorList != nil && reads(BTree(moderatorList), 1/2)
// @ requires commenterList != nil && reads(BTree(commenterList), 1/2)
// @ ensures  reads(BTree(moderatorList), 1/2) && reads(BTree(commenterList), 1/2)
// @ ensures  adminAddr == old(adminAddr)
func assertIsCommenter()

// @ ensures !inPause && inPause == old(inPause)
func assertNotInPause()

// @ requires moderatorList != nil && reads(BTree(moderatorList), 1/2)
// @ requires commenterList != nil && reads(BTree(commenterList), 1/2)
// @ ensures  reads(BTree(moderatorList), 1/2) && reads(BTree(commenterList), 1/2)
func AddComment(_ realm, postSlug, comment string)

// @ requires b != nil && reads(b.Title, 1/4) && reads(b.Prefix, 1/4) && reads(b.Posts, 1/4) && reads(b.PostsPublished, 1/4) && reads(b.PostsAlphabetical, 1/4) && reads(b.NoBreadcrumb, 1/4)
// @ ensures  reads(b.Title, 1/4) && reads(b.Prefix, 1/4) && reads(b.Posts, 1/4) && reads(b.PostsPublished, 1/4) && reads(b.PostsAlphabetical, 1/4) && reads(b.NoBreadcrumb, 1/4) && len(result) >= 0
func Render(path string) string

// @ requires b != nil && reads(b.Title, 1/4) && reads(b.Prefix, 1/4) && reads(b.Posts, 1/4) && reads(b.PostsPublished, 1/4) && reads(b.PostsAlphabetical, 1/4) && reads(b.NoBreadcrumb, 1/4)
// @ ensures  reads(b.Title, 1/4) && reads(b.Prefix, 1/4) && reads(b.Posts, 1/4) && reads(b.PostsPublished, 1/4) && reads(b.PostsAlphabetical, 1/4) && reads(b.NoBreadcrumb, 1/4) && len(result) >= 0
func RenderLastPostsWidget(limit int) string

// @ ensures true
func PostExists(slug string) bool

// @ ensures err == nil
func checkErr(err error)
