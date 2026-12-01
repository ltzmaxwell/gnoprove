// Package atomicswap implements a hash time-locked contract (HTLC) for atomic swaps
// between native coins (ugnot) or GRC20 tokens.
//
// Verified through gnoprove. Every code line below is copied VERBATIM from
// examples/gno.land/r/demo/defi/atomicswap (atomicswap.gno and swap.gno);
// the only additions are `// @` comment lines. Left out: the GRC20 entry
// points (they read a foreign *grc20.Token's fields), and three preimage
// lines of Claim (marked there). Render is included: the tree model now has
// the four walks.
//
// What is proved: no swap the tree holds is both claimed and refunded,
// between any two calls -- every exported function assumes it on the way
// in and owes it on the way out, and a call through a swap's sendFn may
// re-enter. The tree is abstracted by avl/objects, whose assumed contracts
// are this proof's premises.
package atomicswap

import (
	"chain/banker"
	"chain/runtime/unsafe"
	"strconv"
	"time"

	"gno.land/p/nt/avl/v0"
	"gno.land/p/nt/ufmt/v0"
)

// @ use "avl/objects" Swap

// @ invariant for each swap in swaps: !(swap.claimed && swap.refunded)

const defaultTimelockDuration = 7 * 24 * time.Hour // 1w

var (
	swaps   avl.Tree // id -> *Swap
	counter int
)

// NewCoinSwap creates a new atomic swap contract for native coins.
// It uses a default timelock duration.
func NewCoinSwap(cur realm, recipient address, hashlock string) (int, *Swap) {
	timelock := time.Now().Add(defaultTimelockDuration)
	return NewCustomCoinSwap(cur, recipient, hashlock, timelock)
}

// NewCoinSwapWithTimelock creates a new atomic swap contract for native coin.
// It allows specifying a custom timelock duration.
func NewCustomCoinSwap(cur realm, recipient address, hashlock string, timelock time.Time) (int, *Swap) {
	if !cur.Previous().IsUserCall() {
		panic("only user-call (maketx call) accepted")
	}
	sender := cur.Previous().Address()
	sent := unsafe.OriginSend()
	require(len(sent) != 0, "at least one coin needs to be sent")

	// Create the swap
	sendFn := func(cur realm, to address) {
		banker_ := banker.NewBanker(banker.BankerTypeRealmSend, cur)
		pkgAddr := cur.Address()
		banker_.SendCoins(pkgAddr, to, sent)
	}
	amountStr := sent.String()
	swap := newSwap(sender, recipient, hashlock, timelock, amountStr, sendFn)

	counter++
	id := strconv.Itoa(counter)
	swaps.Set(id, swap)
	return counter, swap
}

// Claim loads a registered swap and tries to claim it.
func Claim(cur realm, id int, secret string) {
	swap := mustGet(id)
	swap.Claim(0, cur, secret)
}

// Refund loads a registered swap and tries to refund it.
func Refund(cur realm, id int) {
	swap := mustGet(id)
	swap.Refund(0, cur)
}

// Render returns a list of swaps (simplified) for the homepage, and swap details when specifying a swap ID.
func Render(path string) string {
	if path == "" { // home
		output := ""
		size := swaps.Size()
		max := 10
		swaps.ReverseIterateByOffset(size-max, max, func(key string, value any) bool {
			swap := value.(*Swap)
			output += ufmt.Sprintf("- %s: %s -(%s)> %s - %s\n",
				key, swap.sender, swap.amountStr, swap.recipient, swap.Status())
			return false
		})
		return output
	} else { // by id
		swap := swaps.Get(path)
		if swap == nil {
			return "404"
		}
		return swap.(*Swap).String()
	}
}

// require checks a condition and panics with a message if the condition is false.
// @ ensures check
func require(check bool, msg string) {
	if !check {
		panic(msg)
	}
}

// mustGet retrieves a swap by its id or panics.
// @ ensures held(swaps, strconv.Itoa(id)) && result == object(swaps, strconv.Itoa(id))
func mustGet(id int) *Swap {
	key := strconv.Itoa(id)
	swap := swaps.Get(key)
	if swap == nil {
		panic("unknown swap ID")
	}
	return swap.(*Swap)
}

// Swap represents an atomic swap contract.
type Swap struct {
	sender    address
	recipient address
	hashlock  string
	timelock  time.Time
	claimed   bool
	refunded  bool
	amountStr string
	sendFn    func(cur realm, to address)
}

// @ ensures owns(result.sender) && owns(result.recipient) && owns(result.hashlock) && owns(result.timelock)
// @ ensures owns(result.claimed) && owns(result.refunded) && owns(result.amountStr) && owns(result.sendFn)
// @ ensures !result.claimed && !result.refunded
func newSwap(
	sender address,
	recipient address,
	hashlock string,
	timelock time.Time,
	amountStr string,
	sendFn func(realm, address),
) *Swap {
	require(time.Now().Before(timelock), "timelock must be in the future")
	require(hashlock != "", "hashlock must not be empty")
	return &Swap{
		recipient: recipient,
		sender:    sender,
		hashlock:  hashlock,
		timelock:  timelock,
		claimed:   false,
		refunded:  false,
		sendFn:    sendFn,
		amountStr: amountStr,
	}
}

// Claim allows the recipient to claim the funds if they provide the correct preimage.
// rlm is the cur of the surrounding crossing wrapper; rlm.Previous() is
// the immediate caller of that wrapper, against which we authorize.
func (s *Swap) Claim(_ int, rlm realm, preimage string) {
	require(rlm.IsCurrent(), "unauthorized: rlm is not the caller's live cur")
	require(!s.claimed, "already claimed")
	require(!s.refunded, "already refunded")
	require(rlm.Previous().Address() == s.recipient, "unauthorized")

	// @ (three lines left out: the sha256 preimage check slices a local
	// @ array, `hashlock[:]`, which gnoprove refuses; it guards nothing
	// @ the invariant is about)

	s.claimed = true
	s.sendFn(cross(rlm), s.recipient)
}

// Refund allows the sender to refund the funds after the timelock has expired.
func (s *Swap) Refund(_ int, rlm realm) {
	require(rlm.IsCurrent(), "unauthorized: rlm is not the caller's live cur")
	require(!s.claimed, "already claimed")
	require(!s.refunded, "already refunded")
	require(rlm.Previous().Address() == s.sender, "unauthorized")
	require(time.Now().After(s.timelock), "timelock not expired")

	s.refunded = true
	s.sendFn(cross(rlm), s.sender)
}

func (s Swap) Status() string {
	switch {
	case s.refunded:
		return "refunded"
	case s.claimed:
		return "claimed"
	case s.TimeRemaining() < 0:
		return "expired"
	default:
		return "active"
	}
}

func (s Swap) TimeRemaining() time.Duration {
	remaining := time.Until(s.timelock)
	if remaining < 0 {
		return 0
	}
	return remaining
}

// String returns the current state of the swap.
func (s Swap) String() string {
	return ufmt.Sprintf(
		"- status: %s\n- sender: %s\n- recipient: %s\n- amount: %s\n- hashlock: %s\n- timelock: %s\n- remaining: %s",
		s.Status(), s.sender, s.recipient, s.amountStr, s.hashlock, s.timelock.Format(time.RFC3339), s.TimeRemaining().String(),
	)
}
