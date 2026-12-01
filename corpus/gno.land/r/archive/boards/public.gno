// Verbatim from gno.land/r/archive/boards (public.gno) but for `// @`
// lines: the user-callable entries. Each registers or edits realm state
// owned by the package trees, and every id it returns is non-zero.
// @ use "avl/pkgmap"
package boards

import (
	"chain"
	"chain/runtime/unsafe"
	"strconv"
)

//----------------------------------------
// Public facing functions

// @ requires reads(Tree(gBoardsByName))
// @ ensures  reads(Tree(gBoardsByName))
// @ ensures  result2 == gBoardsByName.Has(name)
// @ ensures  result2 ==> result != 0
// @ ensures  !result2 ==> result == 0
func GetBoardIDFromName(name string) (BoardID, bool) {
	boardI := gBoardsByName.Get(name)
	if boardI == nil {
		return 0, false
	}
	return boardI.(*Board).id, true
}

// @ requires owns(Tree(gBoards)) && owns(Tree(gBoardsByName))
// @ ensures  owns(Tree(gBoards)) && owns(Tree(gBoardsByName))
// @ ensures  gBoardsCtr == old(gBoardsCtr) + 1 && result != 0
// @ ensures  gBoardsByName.Has(name)
func CreateBoard(cur realm, name string) BoardID {
	if !cur.Previous().IsUserCall() {
		panic("invalid non-user call")
	}

	bid := incGetBoardID()
	caller := unsafe.OriginCaller()
	if usernameOf(caller) == "" {
		panic("unauthorized")
	}
	url := "/r/archive/boards:" + name
	board := newBoard(bid, url, name, caller)
	bidkey := boardIDKey(bid)
	gBoards.Set(bidkey, board)
	gBoardsByName.Set(name, board)
	return board.id
}

// checkAnonFee reads unsafe.OriginSend() to verify the anonymous-posting
// fee was attached to the tx. Callers MUST also assert
// cur.Previous().IsUserCall() before calling — see
// docs/resources/effective-gno.md#verifying-inbound-coin-payments.
func checkAnonFee() bool {
	sent := unsafe.OriginSend()
	anonFeeCoin := chain.NewCoin("ugnot", int64(gDefaultAnonFee))
	if len(sent) == 1 && sent[0].IsGTE(anonFeeCoin) {
		return true
	}
	return false
}

// @ requires owns(Tree(gBoards)) && owns(Tree(gBoardsByName))
// @ ensures  owns(Tree(gBoards)) && owns(Tree(gBoardsByName))
// @ ensures  result != 0
func CreateThread(cur realm, bid BoardID, title string, body string) PostID {
	if !cur.Previous().IsUserCall() {
		panic("invalid non-user call")
	}

	caller := unsafe.OriginCaller()
	if usernameOf(caller) == "" {
		if !checkAnonFee() {
			panic("please register, otherwise minimum fee " + strconv.Itoa(gDefaultAnonFee) + " is required if anonymous")
		}
	}
	board := getBoard(bid)
	if board == nil {
		panic("board not exist")
	}
	thread := board.AddThread(caller, title, body)
	return thread.id
}

// @ requires owns(Tree(gBoards)) && owns(Tree(gBoardsByName))
// @ ensures  owns(Tree(gBoards)) && owns(Tree(gBoardsByName))
// @ ensures  result != 0
func CreateReply(cur realm, bid BoardID, threadid, postid PostID, body string) PostID {
	if !cur.Previous().IsUserCall() {
		panic("invalid non-user call")
	}

	caller := unsafe.OriginCaller()
	if usernameOf(caller) == "" {
		if !checkAnonFee() {
			panic("please register, otherwise minimum fee " + strconv.Itoa(gDefaultAnonFee) + " is required if anonymous")
		}
	}
	board := getBoard(bid)
	if board == nil {
		panic("board not exist")
	}
	thread := board.GetThread(threadid)
	if thread == nil {
		panic("thread not exist")
	}
	if postid == threadid {
		reply := thread.AddReply(caller, body)
		return reply.id
	} else {
		post := thread.GetReply(postid)
		reply := post.AddReply(caller, body)
		return reply.id
	}
}

// If dstBoard is private, does not ping back.
// If board specified by bid is private, panics.
// @ requires owns(Tree(gBoards)) && owns(Tree(gBoardsByName))
// @ ensures  owns(Tree(gBoards)) && owns(Tree(gBoardsByName))
// @ ensures  result != 0
func CreateRepost(cur realm, bid BoardID, postid PostID, title string, body string, dstBoardID BoardID) PostID {
	if !cur.Previous().IsUserCall() {
		panic("invalid non-user call")
	}

	caller := unsafe.OriginCaller()
	if usernameOf(caller) == "" {
		// TODO: allow with gDefaultAnonFee payment.
		if !checkAnonFee() {
			panic("please register, otherwise minimum fee " + strconv.Itoa(gDefaultAnonFee) + " is required if anonymous")
		}
	}
	board := getBoard(bid)
	if board == nil {
		panic("src board not exist")
	}
	if board.IsPrivate() {
		panic("cannot repost from a private board")
	}
	dst := getBoard(dstBoardID)
	if dst == nil {
		panic("dst board not exist")
	}
	thread := board.GetThread(postid)
	if thread == nil {
		panic("thread not exist")
	}
	repost := thread.AddRepostTo(caller, title, body, dst)
	return repost.id
}

// @ requires owns(Tree(gBoards)) && owns(Tree(gBoardsByName))
// @ ensures  owns(Tree(gBoards)) && owns(Tree(gBoardsByName))
func DeletePost(cur realm, bid BoardID, threadid, postid PostID, reason string) {
	if !cur.Previous().IsUserCall() {
		panic("invalid non-user call")
	}

	caller := unsafe.OriginCaller()
	board := getBoard(bid)
	if board == nil {
		panic("board not exist")
	}
	thread := board.GetThread(threadid)
	if thread == nil {
		panic("thread not exist")
	}
	if postid == threadid {
		// delete thread
		if !thread.HasPermission(caller, DeletePermission) {
			panic("unauthorized")
		}
		board.DeleteThread(threadid)
	} else {
		// delete thread's post
		post := thread.GetReply(postid)
		if post == nil {
			panic("post not exist")
		}
		if !post.HasPermission(caller, DeletePermission) {
			panic("unauthorized")
		}
		thread.DeletePost(postid)
	}
}

// @ requires owns(Tree(gBoards)) && owns(Tree(gBoardsByName))
// @ ensures  owns(Tree(gBoards)) && owns(Tree(gBoardsByName))
func EditPost(cur realm, bid BoardID, threadid, postid PostID, title, body string) {
	if !cur.Previous().IsUserCall() {
		panic("invalid non-user call")
	}

	caller := unsafe.OriginCaller()
	board := getBoard(bid)
	if board == nil {
		panic("board not exist")
	}
	thread := board.GetThread(threadid)
	if thread == nil {
		panic("thread not exist")
	}
	if postid == threadid {
		// edit thread
		if !thread.HasPermission(caller, EditPermission) {
			panic("unauthorized")
		}
		thread.Update(title, body)
	} else {
		// edit thread's post
		post := thread.GetReply(postid)
		if post == nil {
			panic("post not exist")
		}
		if !post.HasPermission(caller, EditPermission) {
			panic("unauthorized")
		}
		post.Update(title, body)
	}
}
