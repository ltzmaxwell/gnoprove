// Verbatim from gno.land/r/archive/boards (board.gno) but for `// @`
// lines: a Board is keyed by name and holds its threads by id; every
// permission it grants belongs to its creator.
// @ use "avl/map" Board
package boards

import (
	"strconv"
	"time"

	"gno.land/p/nt/avl/v0"
)

//----------------------------------------
// Board

type BoardID uint64

// @ ensures result != ""
func (bid BoardID) String() string {
	return strconv.Itoa(int(bid))
}

type Board struct {
	id        BoardID // only set for public boards.
	url       string
	name      string
	creator   address
	threads   avl.Tree // Post.id -> *Post
	postsCtr  uint64   // increments Post.id
	createdAt time.Time
	deleted   avl.Tree // TODO reserved for fast-delete.
}

func newBoard(id BoardID, url string, name string, creator address) *Board {
	if !reName.MatchString(name) {
		panic("invalid name: " + name)
	}
	exists := gBoardsByName.Has(name)
	if exists {
		panic("board already exists")
	}
	return &Board{
		id:        id,
		url:       url,
		name:      name,
		creator:   creator,
		threads:   avl.Tree{},
		createdAt: time.Now(),
		deleted:   avl.Tree{},
	}
}

/* TODO support this once we figure out how to ensure URL correctness.
// A private board is not tracked by gBoards*,
// but must be persisted by the caller's realm.
// Private boards have 0 id and does not ping
// back the remote board on reposts.
func NewPrivateBoard(_ realm, url string, name string, creator address) *Board {
	return newBoard(0, url, name, creator)
}
*/

// @ requires reads(board.id)
// @ ensures  reads(board.id) && result == (board.id == 0)
func (board *Board) IsPrivate() bool {
	return board.id == 0
}

// @ requires reads(MapTree(board.threads))
// @ ensures  reads(MapTree(board.threads))
// @ ensures  result == nil || result.id == pid
func (board *Board) GetThread(pid PostID) *Post {
	pidkey := postIDKey(pid)
	postI := board.threads.Get(pidkey)
	if postI == nil {
		return nil
	}
	return postI.(*Post)
}

// @ requires owns(MapTree(board.threads)) && owns(board.postsCtr)
// @ ensures  owns(MapTree(board.threads)) && owns(board.postsCtr)
// @ ensures  board.postsCtr == old(board.postsCtr) + 1
// @ ensures  result != nil && result.creator == creator && result.title == title && result.body == body
func (board *Board) AddThread(creator address, title string, body string) *Post {
	pid := board.incGetPostID()
	pidkey := postIDKey(pid)
	thread := newPost(board, pid, creator, title, body, pid, 0, 0)
	board.threads.Set(pidkey, thread)
	return thread
}

// NOTE: this can be potentially very expensive for threads with many replies.
// TODO: implement optional fast-delete where thread is simply moved.
// @ requires owns(MapTree(board.threads))
// @ ensures  owns(MapTree(board.threads))
// @ ensures  board.threads.Size() == old(board.threads.Size()) - 1
func (board *Board) DeleteThread(pid PostID) {
	pidkey := postIDKey(pid)
	_, removed := board.threads.Remove(pidkey)
	if !removed {
		panic("thread does not exist with id " + pid.String())
	}
}

// @ requires reads(board.creator)
// @ ensures  reads(board.creator)
// @ ensures  result == (addr == board.creator && (perm == EditPermission || perm == DeletePermission))
func (board *Board) HasPermission(addr address, perm Permission) bool {
	if board.creator == addr {
		switch perm {
		case EditPermission:
			return true
		case DeletePermission:
			return true
		default:
			return false
		}
	}
	return false
}

// Renders the board for display suitable as plaintext in
// console.  This is suitable for demonstration or tests,
// but not for prod.
// @ ensures result != ""
func (board *Board) RenderBoard() string {
	str := ""
	str += "\\[[post](" + board.GetPostFormURL() + ")]\n\n"
	if board.threads.Size() > 0 {
		board.threads.Iterate("", "", func(key string, value any) bool {
			if str != "" {
				str += "----------------------------------------\n"
			}
			str += value.(*Post).RenderSummary() + "\n"
			return false
		})
	}
	return str
}

func (board *Board) incGetPostID() PostID {
	board.postsCtr++
	return PostID(board.postsCtr)
}

// @ requires reads(board.url)
// @ ensures  reads(board.url)
// @ ensures  replyID == 0 ==> result == board.url + "/" + threadID.String()
// @ ensures  replyID != 0 ==> result == board.url + "/" + threadID.String() + "/" + replyID.String()
func (board *Board) GetURLFromThreadAndReplyID(threadID, replyID PostID) string {
	if replyID == 0 {
		return board.url + "/" + threadID.String()
	} else {
		return board.url + "/" + threadID.String() + "/" + replyID.String()
	}
}

// @ requires reads(board.id)
// @ ensures  reads(board.id) && result != ""
func (board *Board) GetPostFormURL() string {
	return gRealmLink.Call("CreateThread", "bid", board.id.String())
}
