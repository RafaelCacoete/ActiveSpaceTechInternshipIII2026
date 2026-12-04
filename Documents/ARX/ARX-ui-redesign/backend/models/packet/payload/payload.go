// Package payload holds the wire payloads of lib/comms/comms.h, one Go type per
// C struct, encoded and decoded little endian with no padding.
//
// Go struct layout is NOT C struct layout, so nothing here relies on it:
// encoding/binary walks fields in order and inserts no padding, which is what
// makes these match the firmware's __attribute__((packed)) structs. Keep every
// field a fixed-size type -- one int or one bool silently breaks that.
package payload

// MaxPayloadSize is sizeof(payload_t), the largest any payload may be. It is
// set by ack_payload_t: one command id plus its largest body. The parser
// rejects a declared payload size above it exactly as parser_feed does.
//
// It moves whenever that body does -- board_health_t took it from 49 to 53 and
// valves_known to 55, both on 2026-09-22 -- and a stale value here rejects the
// ACK before anything gets to misread it, which is the failure the tests
// caught. The routing ACK (one id plus routing_config_t's 58 bytes) took it to
// 59 on 2026-09-22; the navigator's report, appended to rocket_data_t on
// 2026-09-27, made cortex's STATUS ACK the largest again: 114, then 122 with
// the attitude quaternion, then 124 with copv_pressure (2026-10-01), 129 by
// cortex_flags, 133 with main_pressure and main_temp (2026-12-01).
const MaxPayloadSize = AckCmdSize + RocketDataSize // 133

type IPayload interface {
	ToBytes() []byte
}

// NoBody is embedded by payloads that are only ever received, never sent.
type NoBody struct{}

func (NoBody) ToBytes() []byte { return nil }
