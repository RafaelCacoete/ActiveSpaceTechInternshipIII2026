# Routing config over the wire (2026-09-22)

ARX has a `/config` page that edits which board and channel each valve, pressure,
temperature and weight is on. **Implemented on both sides on 2026-09-22.** The firmware
record is the "Routing config" section of `INV2_Firmware/CLAUDE.md`, and ARX's golden
frames are dumped from the firmware's `encode_packet`.

A cortex flashed before this does not answer. ARX asks once, gives up after 3 retries, and
the page reads "Cortex has not reported its routing".

**Since 2026-11-05 `routing_config_t` is 66 bytes**: `board_id_t hydra_roles[HYDRA_COUNT]`
follows the weights. It gives the role each hydra plays, indexed by its fixed ID; every route
names a role. Each role must be played exactly once. The firmware's `CLAUDE.md`, "Hydra IDs and
roles", has the rest. The sizes below are the original 58-byte layout.

## Wire format

In `lib/comms/comms.h`:

```c
// command_id_t: appended, so every existing id keeps its value
CMD_GET_ROUTING,   // = 10, no payload
CMD_SET_ROUTING,   // = 11, payload routing_config_t

#define ROUTE_UNROUTED BOARD_COUNT   // the value the host tests call UNROUTED

typedef struct __attribute__((packed)) {
    board_id_t board;   // HYDRA_* / LIFT_*, or ROUTE_UNROUTED
    uint8_t channel;    // hydra_valve_id_t / hydra_sensor_id_t / lift_loadcell_id_t
} wire_route_t;         // 2 bytes

typedef struct __attribute__((packed)) {
    wire_route_t valves[VALVE_COUNT];          // 20, valve_id_t order
    wire_route_t pressures[PRESSURE_COUNT];    // 12, pressure_id_t order
    wire_route_t temperatures[TEMP_COUNT];     // 16, temperature_id_t order
    wire_route_t weights[WEIGHT_COUNT];        // 10, weight_id_t order
} routing_config_t;                            // 58
```

`pressure_id_t`, `temperature_id_t` and `weight_id_t` moved there from cortex's
`aggregator.h`, since the struct is sized by them.

`channel` is a `uint8_t` on purpose. `hydra_sensor_id_t` is a plain `enum`, 4 bytes, so
`sensor_route_t` cannot go on the wire as it is.

**`payload_size()`:**

| packet | size |
|---|---|
| `CMD_GET_ROUTING` | 0 |
| `CMD_SET_ROUTING` | `sizeof(routing_config_t)` = 58 |
| `CMD_ACK`, `cmd` ∈ {GET_ROUTING, SET_ROUTING}, sender `CORTEX` | 1 + 58 = 59 |

`ack_payload_t`'s union gains `routing_config_t routing;`. That makes it the largest
member, so **`sizeof(payload_t)` goes 55 → 59 and `MAX_PACKET_SIZE` 65 → 69**. Every board
that links `lib/comms` has to be reflashed. ARX asserts 59 and 69 in `packet_test.go`.

## What cortex does

- **GET**: ACK with the table it is running.
- **SET**:
  - Refuse a payload that is not exactly 58 bytes.
  - Refuse outside `STATE_IDLE`. Re-pointing a valve under a running fill is the thing to
    prevent, and ARX blocks it too, but cortex is the one that decides.
  - Then validate, apply, persist, and ACK with the table it is now running. ARX compares
    that echo with what it sent and logs `[ERR]` if they differ.
  - Refusal is `CMD_NACK {cmd = CMD_SET_ROUTING}`, which ARX shows as "Cortex refused the
    routing".
- **Validation** = `routes_valid` + `sensors_valid` + `lifts_valid`, with one change:
  **`ROUTE_UNROUTED` passes**. A board with an empty slot is normal. ARX checks the same
  rules in `payload/routing.go` `Validate()`:
  - A pressure and a temperature may share a channel number on one board, because they
    are different inputs.
  - Two pressures may not share a channel.
- **Boot**: load from flash (EEPROM emulation, a CRC'd record with a magic). If the stored
  table is absent, corrupt or fails validation, use `DEFAULT_*`.
- **Live tables**: `cortex_t.routing`. Everything that used to read `DEFAULT_*` in
  `tick.cpp` reads that instead, `ox_tank_seen` included.
- **Save**: after the ACK is queued and outside the cortex mutex. A sector erase stalls both
  cores for tens of milliseconds, which only ever happens in IDLE.

## Tests

The firmware side is covered by:

- `test/shared/test_comms/test_routing_wire.cpp`;
- `test/host/test_cortex/test_routing.cpp`;
- `test/host/test_cortex/test_storage.cpp`.

ARX's four routing golden frames in `parser/parser_test.go` are dumped from the firmware's
`encode_packet`. They are what catch the two sides disagreeing.
