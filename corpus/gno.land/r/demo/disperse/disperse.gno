// Verbatim from gno.land/r/demo/disperse but for `// @` lines. Only a user
// call may spend the realm's coins, and a GRC20 dispersal moves no ugnot.
// Value conservation is chain/banker's contract, used here.
package disperse

// @ use "std/realm"
// @ use "chain/banker"
import (
	"chain"
	"chain/banker"
	"chain/runtime/unsafe"

	tokens "gno.land/r/demo/defi/grc20factory"
)

// DisperseUgnot parses receivers and amounts and sends out ugnot
// The function will send out the coins to the addresses and return the leftover coins to the caller
// if there are any to return
// DisperseUgnot pays each address its coin, then returns the rest to the caller.
// @ requires owns(Bank()) && cur.Previous().IsUserCall()
// @ requires len(addresses) == len(coins)
// @ requires for each k, c in coins: c.Amount > 0
// @ ensures owns(Bank()) && coinTotal("ugnot") == old(coinTotal("ugnot"))
func DisperseUgnot(cur realm, addresses []address, coins chain.Coins) {
	// Reject non-EOA callers: unsafe.OriginSend() and the realm-balance
	// check below describe coins that actually landed at this realm only
	// when the caller is a pure EOA. A `maketx run` ephemeral realm or
	// intermediate code realm could otherwise consume the envelope and
	// have this function disperse pre-existing realm balance to
	// attacker-chosen addresses.
	if !cur.Previous().IsUserCall() {
		panic("only user-call (maketx call) accepted")
	}
	coinSent := unsafe.OriginSend()
	caller := cur.Previous().Address()
	realmAddr := cur.Address()
	banker_ := banker.NewBanker(banker.BankerTypeRealmSend, cur)

	if len(addresses) != len(coins) {
		panic(ErrNumAddrValMismatch)
	}

	for _, coin := range coins {
		if coin.Amount <= 0 {
			panic(ErrNegativeCoinAmount)
		}

		if banker_.GetCoin(realmAddr, coin.Denom) < coin.Amount {
			panic(ErrMismatchBetweenSentAndParams)
		}
	}

	// Send coins
	for i := range addresses {
		banker_.SendCoins(realmAddr, addresses[i], chain.NewCoins(coins[i]))
	}

	// Return possible leftover coins
	for _, coin := range coinSent {
		leftoverAmt := banker_.GetCoin(realmAddr, coin.Denom)
		if leftoverAmt > 0 {
			send := chain.Coins{chain.NewCoin(coin.Denom, leftoverAmt)}
			banker_.SendCoins(realmAddr, caller, send)
		}
	}
}

// DisperseUgnotString receives a string of addresses and a string of amounts
// and parses them to be used in DisperseUgnot
// DisperseUgnotString is DisperseUgnot over comma-separated strings.
// @ requires owns(Bank()) && cur.Previous().IsUserCall()
// @ ensures owns(Bank()) && coinTotal("ugnot") == old(coinTotal("ugnot"))
func DisperseUgnotString(cur realm, addresses string, amounts string) {
	parsedAddresses, err := parseAddresses(addresses)
	if err != nil {
		panic(err)
	}

	parsedAmounts, err := parseAmounts(amounts)
	if err != nil {
		panic(err)
	}

	coins := make(chain.Coins, len(parsedAmounts))
	for i, amount := range parsedAmounts {
		coins[i] = chain.NewCoin("ugnot", amount)
	}

	DisperseUgnot(cur, parsedAddresses, coins)
}

// DisperseGRC20 disperses tokens to multiple addresses
// Note that it is necessary to approve the realm to spend the tokens before calling this function
// see the corresponding filetests for examples
// DisperseGRC20 spends the caller's allowance; the realm's ugnot is untouched.
// @ requires owns(Bank())
// @ requires len(addresses) == len(amounts) && len(amounts) == len(symbols)
// @ requires for each k, x in amounts: x >= 0
// @ ensures owns(Bank()) && coinTotal("ugnot") == old(coinTotal("ugnot"))
func DisperseGRC20(cur realm, addresses []address, amounts []int64, symbols []string) {
	caller := cur.Previous().Address()

	if (len(addresses) != len(amounts)) || (len(amounts) != len(symbols)) {
		panic(ErrArgLenAndSentLenMismatch)
	}
	for _, amount := range amounts {
		if amount < 0 {
			panic(ErrInvalidAmount)
		}
	}

	for i := 0; i < len(addresses); i++ {
		tokens.TransferFrom(cross(cur), symbols[i], caller, addresses[i], amounts[i])
	}
}

// DisperseGRC20String receives a string of addresses and a string of tokens
// and parses them to be used in DisperseGRC20
// DisperseGRC20String is DisperseGRC20 over comma-separated strings.
// @ requires owns(Bank())
// @ ensures owns(Bank()) && coinTotal("ugnot") == old(coinTotal("ugnot"))
func DisperseGRC20String(cur realm, addresses string, tokens string) {
	parsedAddresses, err := parseAddresses(addresses)
	if err != nil {
		panic(err)
	}

	parsedAmounts, parsedSymbols, err := parseTokens(tokens)
	if err != nil {
		panic(err)
	}

	DisperseGRC20(cur, parsedAddresses, parsedAmounts, parsedSymbols)
}
