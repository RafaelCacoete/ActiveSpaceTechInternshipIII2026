package packet

import (
	"encoding/binary"
	"fmt"
	"missioncontrol/backend/models/packet/commandid"
	"missioncontrol/backend/models/packet/communicatorid"
	"missioncontrol/backend/models/packet/payload"
)

// Frame layout, byte for byte as lib/comms/comms.h defines it:
//
//	0  sync         0x55
//	1  version      PROTOCOL_VERSION
//	2  senderID
//	3  targetID
//	4  commandID
//	5  payloadSize
//	6  headerCRC    uint16, little endian, over bytes 0..5
//	8  payload      payloadSize bytes
//	   packetCRC    uint16, little endian, over everything before it
//
// Two things the previous generation of this file got wrong and are worth
// stating plainly, because neither fails loudly:
//
//   - There is a version byte at offset 1, and a CRC over the header at offset
//     6. A frame built without them is one or three bytes short and every field
//     after the gap is read as the wrong thing.
//   - The trailing packet CRC exists ONLY when payloadSize > 0. An empty-payload
//     packet -- CMD_STATUS, CMD_ABORT, CMD_ARM, CMD_FIRE, CMD_STOP -- ends after
//     the header CRC at 8 bytes. Appending two more makes the next frame start
//     with two bytes of garbage.
//
// Everything multi-byte is little endian: the boards are RP2040s memcpy'ing
// packed structs, not writing network order.
const (
	SyncByte        byte = 0x55
	ProtocolVersion byte = 1

	HeaderFieldsSize = 6                          // sync..payloadSize
	CRCSize          = 2                          //
	HeaderSize       = HeaderFieldsSize + CRCSize // 8, matches HEADER_SIZE
	MaxPayloadSize   = payload.MaxPayloadSize     // 128, sizeof(payload_t)
	MaxPacketSize    = HeaderSize + MaxPayloadSize + CRCSize
)

type Header struct {
	Sync        byte
	Version     byte
	SenderID    communicatorid.CommunicatorID
	TargetID    communicatorid.CommunicatorID
	CommandID   commandid.CommandID
	PayloadSize byte
}

type Packet struct {
	Header    Header
	HeaderCRC uint16
	Payload   payload.IPayload
	PacketCRC uint16

	// Raw is the payload exactly as it arrived, kept because the typed Payload
	// above is decoded by sender and command and a frame we cannot type is
	// still worth logging.
	Raw []byte
}

// New builds an outbound packet. The caller supplies the payload or nil; the
// size comes from the payload itself, which is what keeps it agreeing with the
// firmware's payload_size().
func New(sender, target communicatorid.CommunicatorID, cmd commandid.CommandID, p payload.IPayload) Packet {
	var body []byte
	if p != nil {
		body = p.ToBytes()
	}

	return Packet{
		Header: Header{
			Sync:        SyncByte,
			Version:     ProtocolVersion,
			SenderID:    sender,
			TargetID:    target,
			CommandID:   cmd,
			PayloadSize: byte(len(body)),
		},
		Payload: p,
		Raw:     body,
	}
}

func NewEmpty(sender, target communicatorid.CommunicatorID, cmd commandid.CommandID) Packet {
	return New(sender, target, cmd, nil)
}

// ToBytes encodes the frame, computing both CRCs. Mirrors encode_packet().
func (p *Packet) ToBytes() []byte {
	body := p.Raw
	if p.Payload != nil {
		body = p.Payload.ToBytes()
	}

	out := make([]byte, 0, HeaderSize+len(body)+CRCSize)
	out = append(out,
		SyncByte,
		ProtocolVersion,
		byte(p.Header.SenderID),
		byte(p.Header.TargetID),
		byte(p.Header.CommandID),
		byte(len(body)),
	)

	out = binary.LittleEndian.AppendUint16(out, CRC(out[:HeaderFieldsSize]))

	// No payload, no trailing CRC -- the frame is the header and stops here.
	if len(body) == 0 {
		return out
	}

	out = append(out, body...)
	out = binary.LittleEndian.AppendUint16(out, CRC(out))

	return out
}

func (p *Packet) String() string {
	return fmt.Sprintf("%s -> %s %s (%dB)",
		p.Header.SenderID, p.Header.TargetID, p.Header.CommandID, p.Header.PayloadSize)
}
