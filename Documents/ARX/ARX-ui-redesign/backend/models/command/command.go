package command

import (
	"encoding/json"
	"fmt"
	"missioncontrol/backend/models/packet"
	"missioncontrol/backend/models/packet/commandid"
	"missioncontrol/backend/models/packet/communicatorid"
	"missioncontrol/backend/models/packet/payload"
	"reflect"
	"time"
)

type WebCommand struct {
	Type string          `json:"type"`
	Data json.RawMessage `json:"data"`
}

var CommandRegistry = make(map[string]reflect.Type)

func init() {
	register := func(name string, cmd ICommand) {
		t := reflect.TypeOf(cmd).Elem()
		CommandRegistry[name] = t
	}

	register("update_valve", &UpdateValveCommand{})
	register("set_outputs", &SetOutputsCommand{})
	register("update_serial_port", &UpdateSerialPortCommand{})
	register("local_log", &LocalLogCommand{})
	register("sd_log", &SdLogCommand{})
	register("fill_exec", &FillExecCommand{})
	register("abort", &AbortCommand{})
	register("stop", &StopCommand{})
	register("arm", &ArmCommand{})
	register("fire", &FireCommand{})
	register("get_routing", &GetRoutingCommand{})
	register("set_routing", &SetRoutingCommand{})
	register("nav_tare", &NavTareCommand{})
}

type LogAction int

const (
	LogStart LogAction = iota
	LogStop
)

type ICommand interface {
	ToString() string
	IsRemote() bool
	ToPacket() packet.Packet
}

// Validator is optional on a command. A command that implements it is checked
// at the websocket boundary and dropped there if it does not pass, so nothing
// downstream has to defend itself against a number an operator typed.
type Validator interface {
	Validate() error
}

// Retrier is optional too: a command that implements it is given up on after
// that many unanswered re-sends instead of being retried forever.
type Retrier interface {
	MaxRetries() int
}

// RetryWindower is optional too: a command that implements it is re-sent only
// while this long has passed since it was first sent, then given up on.
type RetryWindower interface {
	RetryWindow() time.Duration
}

// Timeouter is optional too: a command whose answer takes longer than one hop
// waits this long instead of globals.CommandTimeout.
type Timeouter interface {
	Timeout() time.Duration
}

// RemoteCommand is anything that goes on the wire. Everything ARX sends is
// addressed to cortex: mission control is a bridge and never the target, which
// is also why its own serial-side parser validates as CORTEX.
type RemoteCommand struct{}

func (c *RemoteCommand) IsRemote() bool { return true }

type LocalCommand struct{}

func (c *LocalCommand) IsRemote() bool          { return false }
func (c *LocalCommand) ToPacket() packet.Packet { return packet.Packet{} }

type IResponse interface {
	IsResponse()
}

func (ParsedStatusResponse) IsResponse() {}
func (ParsedHydraResponse) IsResponse()  {}
func (ParsedAckResponse) IsResponse()    {}
func (ParsedNackResponse) IsResponse()   {}

type Response struct {
	SyncByteTime time.Time
	DataRate     int
	Data         IResponse
}

// ParsedAckResponse is a bare acknowledgement -- SET_VALVE, SET_OUTPUTS, ABORT,
// ARM, FIRE. It carries no data beyond which command is being acknowledged.
type ParsedAckResponse struct {
	Sender communicatorid.CommunicatorID `json:"sender"`
	Cmd    commandid.CommandID           `json:"cmd"`
}

type ParsedNackResponse struct {
	Sender communicatorid.CommunicatorID `json:"sender"`
	Cmd    commandid.CommandID           `json:"cmd"`
}

// ResponseFromPacket turns a parsed packet into something the mission control
// loop can act on.
//
// The shape follows the SENDER, not the command: an ACK from cortex carries the
// whole rocket, one from a hydra carries that board's raw data, and one for any
// command other than CMD_STATUS carries only the id being acknowledged. That is
// the rule payload_size() applies in the firmware, and keeping the two in step
// is what stops a silent misparse.
func ResponseFromPacket(pkt *packet.Packet, syncTime time.Time) (Response, error) {
	res := Response{SyncByteTime: syncTime, DataRate: -1}

	switch p := pkt.Payload.(type) {
	case *payload.Ack:
		switch {
		case p.Routing != nil:
			res.Data = ParsedRoutingResponse{Cmd: p.Cmd, Routing: RoutingFromWire(p.Routing)}
		case p.Rocket != nil:
			res.Data = statusFromRocketData(p.Rocket)
		case p.Hydra != nil:
			res.Data = hydraFromRaw(pkt.Header.SenderID, p.Hydra)
		case p.Ignition != nil:
			res.Data = ignitionFromData(p.Ignition)
		default:
			res.Data = ParsedAckResponse{Sender: pkt.Header.SenderID, Cmd: p.Cmd}
		}
		return res, nil

	case *payload.Nack:
		res.Data = ParsedNackResponse{Sender: pkt.Header.SenderID, Cmd: p.Cmd}
		return res, nil

	case nil:
		return res, fmt.Errorf("no payload to act on in %s", pkt.String())
	}

	return res, fmt.Errorf("unsupported payload %T in %s", pkt.Payload, pkt.String())
}
