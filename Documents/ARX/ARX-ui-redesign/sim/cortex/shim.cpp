// The simulator's cortex: the firmware's own tick, compiled to WebAssembly.
//
// Nothing here decides anything. Every call is a thin adapter from bytes to
// the pure functions in INV2_Firmware/src/cortex/include/tick.h, exactly as
// src/cortex/src/tasks.cpp adapts them to the radio, the RS485 bus and the
// navigator UART -- so the state machine, the fill loops, ox safety, routing,
// pressure decoding and board health a trainee meets in ARX's simulator are
// the code that flies, not a model of it.
//
// Bytes cross through two fixed buffers, sim_in and sim_out. A call that takes
// a frame reads `len` bytes from sim_in; one that produces a frame writes it to
// sim_out and returns its length (0 for none).
//
// Built by build.sh against a committed firmware revision; the Go host is
// backend/sim/cortex.go.

#include "tick.h"
#include "pressure.h"
#include "routing.h"

#include <string.h>

#define EXPORT(name) extern "C" __attribute__((export_name(#name)))

#ifndef FIRMWARE_REV
#define FIRMWARE_REV "unknown"
#endif

static cortex_t cortex;
static parser_t ground_parser;
static parser_t bus_parser;
static parser_t nav_parser;

static uint8_t in_buf[512];
static uint8_t out_buf[512];

EXPORT(sim_in) uint8_t *sim_in(void) { return in_buf; }
EXPORT(sim_out) uint8_t *sim_out(void) { return out_buf; }
EXPORT(sim_rev) const char *sim_rev(void) { return FIRMWARE_REV; }

// What the host checks before trusting the module: a wasm built from a
// firmware on a different wire revision than ARX would decode as garbage.
EXPORT(sim_size) uint32_t sim_size(uint32_t which)
{
    switch (which) {
    case 0: return sizeof(rocket_data_t);
    case 1: return sizeof(payload_t);
    case 2: return MAX_PACKET_SIZE;
    case 3: return sizeof(routing_config_t);
    case 4: return sizeof(hydra_raw_data_t);
    case 5: return sizeof(hydra_outputs_t);
    case 6: return sizeof(navigator_data_t);
    default: return 0;
    }
}

EXPORT(sim_init) void sim_init(uint32_t t_ms)
{
    cortex_init(&cortex, t_ms);
    parser_init(&ground_parser, CORTEX);
    parser_init(&bus_parser, CORTEX);
    parser_init(&nav_parser, CORTEX);
}

// One whole frame from sim_in through a parser. True with the packet in
// p->packet when it validated.
static bool take(parser_t *p, uint32_t len, uint32_t t_ms)
{
    if (len > sizeof(in_buf)) return false;
    parser_reset(p);
    for (uint32_t i = 0; i < len; ++i) {
        if (parser_feed(p, in_buf[i], t_ms) == COMMS_OK) return true;
    }
    return false;
}

static uint32_t emit(const packet_t *pkt)
{
    uint32_t len = 0;
    if (encode_packet(pkt, out_buf, sizeof(out_buf), &len) != COMMS_OK) return 0;
    return len;
}

// A ground frame, as cortex_ground_handler takes it: note the link, dispatch,
// step, reply. Returns the reply's length in sim_out.
EXPORT(sim_ground) uint32_t sim_ground(uint32_t len, uint32_t t_ms,
                                       int32_t rssi_dbm, int32_t snr_qdb)
{
    if (!take(&ground_parser, len, t_ms)) return 0;

    cortex_note_link(&cortex, (float)rssi_dbm, (float)snr_qdb / 4.0f);
    sm_event_t ev = cortex_on_ground_packet(&cortex, &ground_parser.packet);
    cortex_step(&cortex, ev, t_ms);

    packet_t ack;
    cortex_reply(&cortex, &ground_parser.packet, &ack);
    // A routing table cortex took would be saved to flash here; the
    // simulator keeps it in memory for the life of the session.
    cortex.routing_unsaved = false;
    return emit(&ack);
}

// cortex_tick: one pass of the machine with no event.
EXPORT(sim_tick) void sim_tick(uint32_t t_ms) { cortex_step(&cortex, EV_NONE, t_ms); }

// The next frame on the RS485 bus: a STATUS poll or a SET_OUTPUTS.
EXPORT(sim_bus_next) uint32_t sim_bus_next(uint32_t t_ms)
{
    packet_t pkt;
    cortex_next_tx(&cortex, t_ms, &pkt);
    return emit(&pkt);
}

EXPORT(sim_bus_reply) uint32_t sim_bus_reply(uint32_t len, uint32_t t_ms)
{
    if (!take(&bus_parser, len, t_ms)) return 0;
    cortex_on_bus_reply(&cortex, &bus_parser.packet, t_ms);
    return 1;
}

EXPORT(sim_bus_timeout) void sim_bus_timeout(uint32_t t_ms) { cortex_on_bus_timeout(&cortex, t_ms); }

EXPORT(sim_nav) uint32_t sim_nav(uint32_t len, uint32_t t_ms)
{
    if (!take(&nav_parser, len, t_ms)) return 0;
    cortex_on_navigator_packet(&cortex, &nav_parser.packet, t_ms);
    return 1;
}

EXPORT(sim_nav_next) uint32_t sim_nav_next(void)
{
    packet_t pkt;
    if (!cortex_nav_next_tx(&cortex, &pkt)) return 0;
    return emit(&pkt);
}

// State and substate, for the host's tests and the training engine.
EXPORT(sim_state) uint32_t sim_state(void)
{
    return (uint32_t)cortex.sm.state | ((uint32_t)cortex.sm.substate << 8) |
           ((uint32_t)cortex.sm.ox_safety << 16);
}

// The routing cortex runs, as routing_config_t in sim_out: the simulated
// hydras put each signal on the channel the table says.
EXPORT(sim_routing) uint32_t sim_routing(void)
{
    routing_config_t wire;
    routing_to_wire(&cortex.routing, &wire);
    memcpy(out_buf, &wire, sizeof(wire));
    return sizeof(wire);
}

// The transducer behind a pressure_id_t: full scale in the low 16 bits, the
// range above. The simulated hydras encode counts with it.
EXPORT(sim_pressure_spec) uint32_t sim_pressure_spec(uint32_t id)
{
    if (id >= PRESSURE_COUNT) return 0;
    return (uint32_t)PRESSURE_SPECS[id].full_scale_bar |
           ((uint32_t)PRESSURE_SPECS[id].range << 16);
}
