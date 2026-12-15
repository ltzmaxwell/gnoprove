// Sidecar formal specification for gno.land/p/aib/ibc/host/v0/packet_key.gno
// (unmodified All in Bits ICS-024 packet key domain-separation helpers,
// allinbits/gno-realms@60d6e5f).
//
// Proves Tier 1 ICS-024 key-space domain separation across all 6 functions:
//   - PacketCommitmentPrefixKey / PacketReceiptPrefixKey / PacketAcknowledgementPrefixKey:
//     exact length len(clientID)+1 and pairwise-distinct domain tag bytes
//     (PacketCommitmentBasePrefix=1, PacketReceiptBasePrefix=2,
//     PacketAcknowledgementBasePrefix=3) at index len(clientID)
//   - PacketCommitmentKey / PacketReceiptKey / PacketAcknowledgementKey:
//     exact length len(clientID)+9 with the same pairwise-distinct tag bytes
//     at index len(clientID), guaranteeing commitments, receipts, and
//     acknowledgements can never collide for any clientID or sequence.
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
