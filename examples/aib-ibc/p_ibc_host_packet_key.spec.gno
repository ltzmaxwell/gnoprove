// Sidecar formal specification for gno.land/p/aib/ibc/host/v0/packet_key.gno
// (unmodified All in Bits ICS-024 packet key domain-separation helpers,
// allinbits/gno-realms@60d6e5f).
//
// Proves Phase 1 ICS-024 key-length and tag-byte separation across all 6 functions:
//   - PacketCommitmentPrefixKey / PacketReceiptPrefixKey / PacketAcknowledgementPrefixKey:
//     exact length len(clientID)+1 and pairwise-distinct domain tag bytes
//     (PacketCommitmentBasePrefix=1, PacketReceiptBasePrefix=2,
//     PacketAcknowledgementBasePrefix=3) at index len(clientID).
//   - PacketCommitmentKey / PacketReceiptKey / PacketAcknowledgementKey:
//     exact length len(clientID)+9 with the same pairwise-distinct tag bytes
//     at index len(clientID), separating commitment, receipt, and
//     acknowledgement keys for any fixed len(clientID).
//
// NOT PROVED here: prefix bytes [0..len(clientID)-1] (clientID content) and
// suffix bytes [len(clientID)+1..len(clientID)+8] (big-endian sequence) are
// unconstrained by this Phase 1 spec; zeroing clientID or sequence bytes still
// verifies, so full injectivity across distinct (clientID, sequence) pairs is
// outside the current claim.
package host

// @ use "aib/encoding"

// @ ensures result != nil && ownsAll(result)
// @ ensures len(result) == len(clientID) + 1
// @ ensures view(result)[len(clientID)] == PacketCommitmentBasePrefix
func PacketCommitmentPrefixKey(clientID string) []byte

// @ ensures result != nil && ownsAll(result)
// @ ensures len(result) == len(clientID) + 9
// @ ensures view(result)[len(clientID)] == PacketCommitmentBasePrefix
func PacketCommitmentKey(clientID string, sequence uint64) []byte

// @ ensures result != nil && ownsAll(result)
// @ ensures len(result) == len(clientID) + 1
// @ ensures view(result)[len(clientID)] == PacketReceiptBasePrefix
func PacketReceiptPrefixKey(clientID string) []byte

// @ ensures result != nil && ownsAll(result)
// @ ensures len(result) == len(clientID) + 9
// @ ensures view(result)[len(clientID)] == PacketReceiptBasePrefix
func PacketReceiptKey(clientID string, sequence uint64) []byte

// @ ensures result != nil && ownsAll(result)
// @ ensures len(result) == len(clientID) + 1
// @ ensures view(result)[len(clientID)] == PacketAcknowledgementBasePrefix
func PacketAcknowledgementPrefixKey(clientID string) []byte

// @ ensures result != nil && ownsAll(result)
// @ ensures len(result) == len(clientID) + 9
// @ ensures view(result)[len(clientID)] == PacketAcknowledgementBasePrefix
func PacketAcknowledgementKey(clientID string, sequence uint64) []byte
