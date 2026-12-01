package ghverify

// Verbatim from gno.land/r/gnoland/ghverify (contract.gno) but for `// @` lines.
// The gnorkle oracle owns the feed machinery; what a call adds there is
// described, never stated as a clause.
// @ use "bptree/map"
// @ invariant owns(BTree(handleToAddressMap)) && owns(BTree(addressToHandleMap))

import (
	"chain"
	"chain/runtime/unsafe"
	"errors"

	"gno.land/p/demo/gnorkle/feeds/static/v0"
	"gno.land/p/demo/gnorkle/gnorkle/v0"
	"gno.land/p/demo/gnorkle/message/v0"
	"gno.land/p/nt/bptree/v0"
)

const (
	// The agent should send this value if it has verified the github handle.
	verifiedResult = "OK"
)

var (
	ownerAddress = unsafe.OriginCaller()
	oracle       *gnorkle.Instance
	postHandler  postGnorkleMessageHandler

	handleToAddressMap = bptree.NewBPTree32()
	addressToHandleMap = bptree.NewBPTree32()
)

func init() {
	oracle = gnorkle.NewInstance()
	oracle.AddToWhitelist("", []string{string(ownerAddress)})
}

type postGnorkleMessageHandler struct{}

// Handle does post processing after a message is ingested by the oracle feed. It extracts the value to realm
// storage and removes the feed from the oracle.
// Handle records a verified handle/address pair and drops the consumed feed;
// a malformed feed returns an error. The oracle has no module.
// @ ensures true
func (h postGnorkleMessageHandler) Handle(i *gnorkle.Instance, funcType message.FuncType, feed gnorkle.Feed) error {
	if funcType != message.FuncTypeIngest {
		return nil
	}

	result, _, consumable := feed.Value()
	if !consumable {
		return nil
	}

	// The value is consumable, meaning the ingestion occurred, so we can remove the feed from the oracle
	// after saving it to realm storage.
	defer oracle.RemoveFeed(feed.ID())

	// Couldn't verify; nothing to do.
	if result.String != verifiedResult {
		return nil
	}

	feedTasks := feed.Tasks()
	if len(feedTasks) != 1 {
		return errors.New("expected feed to have exactly one task")
	}

	task, ok := feedTasks[0].(*verificationTask)
	if !ok {
		return errors.New("expected ghverify task")
	}

	handleToAddressMap.Set(task.githubHandle, task.gnoAddress)
	addressToHandleMap.Set(task.gnoAddress, task.githubHandle)
	return nil
}

// RequestVerification creates a new static feed with a single task that will
// instruct an agent to verify the github handle / gno address pair.
// @ ensures true
func RequestVerification(cur realm, githubHandle string) {
	gnoAddress := string(unsafe.OriginCaller())
	if err := oracle.AddFeeds(
		static.NewSingleValueFeed(
			gnoAddress,
			"string",
			&verificationTask{
				gnoAddress:   gnoAddress,
				githubHandle: githubHandle,
			},
		),
	); err != nil {
		panic(err)
	}
	chain.Emit(
		"verification_requested",
		"from", gnoAddress,
		"handle", githubHandle,
	)
}

// GnorkleEntrypoint is the entrypoint to the gnorkle oracle handler.
// @ ensures true
func GnorkleEntrypoint(cur realm, message string) string {
	result, err := oracle.HandleMessage(message, postHandler)
	if err != nil {
		panic(err)
	}

	return result
}

// SetOwner transfers ownership of the contract to the given address.
// @ ensures ownerAddress == owner
func SetOwner(_ realm, owner address) {
	if ownerAddress != unsafe.OriginCaller() {
		panic("only the owner can set a new owner")
	}

	ownerAddress = owner

	// In the context of this contract, the owner is the only one that can
	// add new feeds to the oracle.
	oracle.ClearWhitelist("")
	oracle.AddToWhitelist("", []string{string(ownerAddress)})
}

// GetHandleByAddress returns the github handle associated with the given gno address.
// @ requires reads(BTree(addressToHandleMap), wildcard)
// @ ensures  reads(BTree(addressToHandleMap), wildcard)
// @ ensures  result != "" ==> bstored(addressToHandleMap, address_XXX) != nil
func GetHandleByAddress(cur realm, address_XXX string) string {
	if value := addressToHandleMap.Get(address_XXX); value != nil {
		return value.(string)
	}

	return ""
}

// GetAddressByHandle returns the gno address associated with the given github handle.
// @ requires reads(BTree(handleToAddressMap), wildcard)
// @ ensures  reads(BTree(handleToAddressMap), wildcard)
// @ ensures  result != "" ==> bstored(handleToAddressMap, handle) != nil
func GetAddressByHandle(cur realm, handle string) string {
	if value := handleToAddressMap.Get(handle); value != nil {
		return value.(string)
	}

	return ""
}

// Render returns a json object string will all verified handle -> address mappings.
// @ requires reads(BTree(handleToAddressMap), wildcard)
// @ ensures  reads(BTree(handleToAddressMap), wildcard)
// @ ensures  len(result) >= 2
func Render(_ string) string {
	result := "{"
	var appendComma bool
	handleToAddressMap.Iterate("", "", func(handle string, address_XXX any) bool {
		if appendComma {
			result += ","
		}

		result += `"` + handle + `": "` + address_XXX.(string) + `"`
		appendComma = true

		return false
	})

	return result + "}"
}
