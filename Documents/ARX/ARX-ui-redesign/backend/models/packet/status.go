package packet

import (
	"bytes"
	"encoding/binary"
	"fmt"

	"missioncontrol/backend/models/packet/commandid"
	"missioncontrol/backend/models/packet/communicatorid"
	"missioncontrol/backend/models/packet/payload"
)

// CortexStatusAck encodes cortex's answer to a STATUS: an ACK from cortex to
// mission control carrying the acked command and rocket_data_t, as
// cortex_reply builds it. For what has to produce cortex's frames without a
// cortex -- the demo recording, tests.
func CortexStatusAck(r payload.RocketData) ([]byte, error) {
	var body bytes.Buffer
	body.WriteByte(byte(commandid.Status))

	if err := binary.Write(&body, binary.LittleEndian, &r); err != nil {
		return nil, err
	}

	if got := body.Len(); got != payload.AckCmdSize+payload.RocketDataSize {
		return nil, fmt.Errorf("ack body is %d bytes, want %d",
			got, payload.AckCmdSize+payload.RocketDataSize)
	}

	pkt := Packet{
		Header: Header{
			Sync:        SyncByte,
			Version:     ProtocolVersion,
			SenderID:    communicatorid.Cortex,
			TargetID:    communicatorid.MissionControl,
			CommandID:   commandid.Ack,
			PayloadSize: byte(body.Len()),
		},
		Raw: body.Bytes(),
	}

	return pkt.ToBytes(), nil
}
