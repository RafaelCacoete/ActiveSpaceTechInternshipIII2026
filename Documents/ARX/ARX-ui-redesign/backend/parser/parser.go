// Package parser turns a byte stream into packets, mirroring parser_feed() in
// lib/comms/comms.cpp state for state.
//
// It is a byte-at-a-time state machine over one accumulating buffer rather than
// the field table it replaced, because the frame is not a fixed sequence of
// fields: a packet with no payload ends at the header CRC, and one with a
// payload continues into a second CRC. Following the firmware's own shape is
// what keeps the two in agreement.
package parser

import (
	"encoding/binary"
	"fmt"
	"log"
	"missioncontrol/backend/globals"
	"missioncontrol/backend/models/command"
	"missioncontrol/backend/models/packet"
	"missioncontrol/backend/models/packet/commandid"
	"missioncontrol/backend/models/packet/communicatorid"
	"missioncontrol/backend/models/packet/payload"
	"time"
)

// PacketTimeout is PACKET_TIMEOUT_MS. It starts at the sync byte, so a line
// that says nothing at all never trips it -- only one that stops mid-frame.
const PacketTimeout = 150 * time.Millisecond

type State byte

const (
	WaitSync State = iota
	Version
	Sender
	Target
	Command
	PayloadSize
	HeaderCRC
	Payload
	PacketCRC
)

type Parser struct {
	// MyID is the id this parser answers to. A frame addressed anywhere else is
	// dropped, the same rule every board applies -- ARX is MissionControl.
	MyID communicatorid.CommunicatorID
	// AnyTarget takes frames whatever they are addressed to: the simulator
	// sits where the radio is and has to hear frames for every board.
	AnyTarget bool
	// NoTimeout turns off PacketTimeout, for a parser reading a recording:
	// the file's bytes come as fast as it can read them, so the wire's
	// timeout means nothing there, and asking the clock on every byte was
	// most of the time an hour of a cortex card took to decode.
	NoTimeout bool

	// Where Run reads bytes and sends responses. NewParser joins the live link.
	Link *globals.Link

	state State
	buf   []byte

	packetStart  time.Time
	SyncByteTime time.Time

	AccumulatedBytes int
}

func NewParser() *Parser {
	p := &Parser{MyID: communicatorid.MissionControl, Link: globals.Live}
	p.Reset()
	return p
}

func (p *Parser) Reset() {
	p.state = WaitSync
	p.buf = p.buf[:0]
}

// declaredPayloadSize is the size byte out of the buffer, valid once the header
// has been accumulated.
func (p *Parser) declaredPayloadSize() int { return int(p.buf[5]) }

// CheckTimeout drops a frame that started and then stalled. Called on a ticker
// as well as per byte, so a stall with no following byte still clears.
func (p *Parser) CheckTimeout() {
	if p.state == WaitSync {
		return
	}

	if time.Since(p.packetStart) >= PacketTimeout {
		log.Printf("parser: frame abandoned after %v", time.Since(p.packetStart))
		p.Reset()
	}
}

// ParseByte feeds one byte. Returns a packet when a whole valid frame has
// arrived, an error when the frame is rejected (and the parser resets), or
// nil, nil while it is still hungry.
func (p *Parser) ParseByte(b byte) (*packet.Packet, error) {
	// Same rule as parser_feed: the timeout is checked before the byte is
	// taken, and a sync byte arriving late starts a fresh frame rather than
	// being reported as an error.
	if !p.NoTimeout && p.state != WaitSync && time.Since(p.packetStart) >= PacketTimeout {
		p.Reset()
		if b != packet.SyncByte {
			return nil, fmt.Errorf("packet timeout")
		}
	}

	p.buf = append(p.buf, b)

	switch p.state {
	case WaitSync:
		if b != packet.SyncByte {
			p.Reset()
			return nil, nil // not an error: this is how the line resynchronises
		}
		if !p.NoTimeout {
			p.packetStart = time.Now()
			p.SyncByteTime = p.packetStart
		}
		p.state = Version

	case Version:
		if b != packet.ProtocolVersion {
			p.Reset()
			return nil, fmt.Errorf("protocol version 0x%02X, want 0x%02X", b, packet.ProtocolVersion)
		}
		p.state = Sender

	case Sender:
		if !communicatorid.CommunicatorID(b).IsValid() {
			p.Reset()
			return nil, fmt.Errorf("invalid sender id 0x%02X", b)
		}
		p.state = Target

	case Target:
		if !p.AnyTarget && communicatorid.CommunicatorID(b) != p.MyID && communicatorid.CommunicatorID(b) != communicatorid.Broadcast {
			p.Reset()
			return nil, fmt.Errorf("target 0x%02X is not us", b)
		}
		p.state = Command

	case Command:
		if !commandid.CommandID(b).IsValid() {
			p.Reset()
			return nil, fmt.Errorf("invalid command id 0x%02X", b)
		}
		p.state = PayloadSize

	case PayloadSize:
		if int(b) > payload.MaxPayloadSize {
			p.Reset()
			return nil, fmt.Errorf("payload size %d exceeds %d", b, payload.MaxPayloadSize)
		}
		p.state = HeaderCRC

	case HeaderCRC:
		if len(p.buf) < packet.HeaderSize {
			break // the CRC is two bytes; wait for the second
		}

		want := binary.LittleEndian.Uint16(p.buf[packet.HeaderFieldsSize:packet.HeaderSize])
		if got := packet.CRC(p.buf[:packet.HeaderFieldsSize]); got != want {
			p.Reset()
			return nil, fmt.Errorf("header CRC: computed %04X, received %04X", got, want)
		}

		// An empty payload ends the frame here -- there is no trailing CRC.
		if p.declaredPayloadSize() == 0 {
			return p.finish()
		}

		p.state = Payload

	case Payload:
		if len(p.buf) >= packet.HeaderSize+p.declaredPayloadSize() {
			p.state = PacketCRC
		}

	case PacketCRC:
		end := packet.HeaderSize + p.declaredPayloadSize()
		if len(p.buf) < end+packet.CRCSize {
			break
		}

		want := binary.LittleEndian.Uint16(p.buf[end : end+packet.CRCSize])
		if got := packet.CRC(p.buf[:end]); got != want {
			p.Reset()
			return nil, fmt.Errorf("packet CRC: computed %04X, received %04X", got, want)
		}

		return p.finish()
	}

	return nil, nil
}

// finish decodes the accumulated buffer and clears the parser for the next one.
func (p *Parser) finish() (*packet.Packet, error) {
	size := p.declaredPayloadSize()

	pkt := &packet.Packet{
		Header: packet.Header{
			Sync:        p.buf[0],
			Version:     p.buf[1],
			SenderID:    communicatorid.CommunicatorID(p.buf[2]),
			TargetID:    communicatorid.CommunicatorID(p.buf[3]),
			CommandID:   commandid.CommandID(p.buf[4]),
			PayloadSize: p.buf[5],
		},
		HeaderCRC: binary.LittleEndian.Uint16(p.buf[packet.HeaderFieldsSize:packet.HeaderSize]),
	}

	if size > 0 {
		pkt.Raw = append([]byte(nil), p.buf[packet.HeaderSize:packet.HeaderSize+size]...)
		pkt.PacketCRC = binary.LittleEndian.Uint16(p.buf[packet.HeaderSize+size:])
	}

	p.Reset()

	// The frame is valid whatever the payload turns out to be, so a payload we
	// cannot type is returned with the error rather than instead of it: the
	// header is still worth logging.
	switch pkt.Header.CommandID {
	case commandid.Ack:
		ack, err := payload.DecodeAck(pkt.Header.SenderID, pkt.Raw)
		if err != nil {
			return pkt, err
		}
		pkt.Payload = ack

	case commandid.Nack:
		if len(pkt.Raw) < payload.NackPayloadSize {
			return pkt, fmt.Errorf("nack payload is empty")
		}
		pkt.Payload = &payload.Nack{Cmd: commandid.CommandID(pkt.Raw[0])}
	}

	return pkt, nil
}

func (p *Parser) Run() {
	defer close(p.Link.Responses)

	timeoutTicker := time.NewTicker(PacketTimeout / 2)
	defer timeoutTicker.Stop()

	networkPerformanceTicker := time.NewTicker(1 * time.Second)
	defer networkPerformanceTicker.Stop()

	for {
		select {
		case chunk, ok := <-p.Link.Bytes:
			if !ok {
				return
			}

			p.AccumulatedBytes += len(chunk)

			for _, b := range chunk {
				pkt, err := p.ParseByte(b)
				if err != nil {
					log.Printf("parser: %v", err)
					continue
				}
				if pkt == nil {
					continue
				}

				res, err := command.ResponseFromPacket(pkt, p.SyncByteTime)
				if err != nil {
					log.Printf("parser: %v", err)
					continue
				}

				p.Link.Responses <- res
			}

		case <-timeoutTicker.C:
			p.CheckTimeout()

		case <-networkPerformanceTicker.C:
			bps := p.AccumulatedBytes
			p.AccumulatedBytes = 0

			p.Link.Responses <- command.Response{
				SyncByteTime: time.Now(),
				DataRate:     bps,
				Data:         nil,
			}
		}
	}
}
