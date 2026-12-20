# WebSocket API – Server Protocol

**Endpoint:** `ws://localhost:3003/ws`  
**Transport:** Native WebSocket  
**Payload format:** JSON text frames

The server supports multiple simultaneous spectator connections. Each connection can have one active region subscription. A new subscription replaces the previous one.

## 1. Connection established

**Direction:** Server → Client  
**Trigger:** Automatically when a WebSocket connection is established.

### Output

```json
{
  "type": "connected",
  "world": {
    "width": 300,
    "height": 200
  }
}
```

The `world` dimensions describe the bounded world in the current example server.

## 2. Subscribe to a region

**Direction:** Client → Server
**Purpose:** Subscribe to a rectangular region. Replaces the connection's previous subscription.

### Input

```json
{
  "type": "subscribe",
  "requestId": 1,
  "x": 0,
  "y": 0,
  "width": 100,
  "height": 75
}
```

| Field | Type | Description |
|---|---|---|
| `type` | string | Must be `subscribe` |
| `requestId` | integer | Client-generated subscription/request identifier |
| `x` | integer | Region's absolute world X coordinate, modulo `2^32` |
| `y` | integer | Region's absolute world Y coordinate, modulo `2^32` |
| `width` | integer | Region width; must be positive |
| `height` | integer | Region height; must be positive |

The current example server also limits the requested width and height to the world dimensions.

### Output: subscription acknowledged

**Direction:** Server → Client

```json
{
  "type": "subscribed",
  "requestId": 1
}
```

### Output: initial snapshot

**Direction:** Server → Client

```json
{
  "type": "snapshot",
  "requestId": 1,
  "x": 0,
  "y": 0,
  "width": 100,
  "height": 75,
  "format": 4,
  "changes": "013456789ABCDEF..."
}
```

The snapshot uses format 4 and contains the complete subscribed region as one
HEX-encoded bitmask. Cells are ordered row by row, from the region's top-left
cell at index 0 to its bottom-right cell at index `width * height - 1`. A set
bit means the cell is alive; a clear bit means it is dead. The mask contains
`(width * height + 3) / 4` HEX digits, with bits packed low-endian within each
digit.

Coordinates in snapshots and updates are **absolute world coordinates**, not coordinates relative to the subscribed region. Coordinates wrap toroidally in the range `0` to `2^32 - 1`.

## 3. Start a new life

**Direction:** Client → Server
**Purpose:** Add a set of live cells to the world at the supplied absolute origin.

### Input

```json
{
  "type": "newlife",
  "life": [[0, 0], [1, 0], [0, 1], [1, 1]],
  "x": 10,
  "y": 20
}
```

| Field | Type | Description |
|---|---|---|
| `type` | string | Must be `newlife` |
| `life` | array | Relative `[x, y]` coordinates of the cells to create |
| `x` | integer | Absolute world X coordinate of the life origin, modulo `2^32` |
| `y` | integer | Absolute world Y coordinate of the life origin, modulo `2^32` |

Each cell in `life` is created at `x + cell[0], y + cell[1]`. Cell coordinates wrap toroidally in the range `0` to `2^32 - 1`.

## 4. Save the current lifeforms

**Direction:** Client → Server  
**Purpose:** Store the current lifeforms in the server's save file.

### Input

```json
{
  "type": "save"
}
```

The server stores the current world lifeforms in its save file. This command has no required fields.

## 5. Load saved lifeforms

**Direction:** Client → Server  
**Purpose:** Replace the current world lifeforms with those stored in the server's save file.

### Input

```json
{
  "type": "load"
}
```

The server loads lifeforms from its save file. Clients with an active subscription receive the resulting cell changes through the normal update protocol.

## 6. Live cell updates

**Direction:** Server → Client  
**Trigger:** Automatically when cells change inside the active subscribed region.

### Output

Support both formats of changes:
Long format 1:
```json
[
  { "x": 10, "y": 20, "alive": false },
  { "x": 12, "y": 20, "alive": true },
  { "x": 15, "y": 30, "alive": false }
]
```

Use shorter format 2 like this:
```json
[
  [ // cells with change to 0
    [10, 20],
    [15, 30]
  ],
  [ // cells with change to 1
    [12, 20]
  ]
]
```

Example:

```json
{
  "type": "update",
  "requestId": 1,
  "frameId": 42,
  "format": 1,
  "changes": {
    { "x": 10, "y": 20, "alive": false },
    { "x": 12, "y": 20, "alive": true },
    { "x": 15, "y": 30, "alive": false }
  },
}
```

```json
{
  "type": "update",
  "requestId": 1,
  "frameId": 42,
  "format": 2,
  "changes": [
    [ // cells with change to 0
      [10, 20],
      [15, 30]
    ],
    [ // cells with change to 1
      [12, 20]
    ]
  ]
}
```

Format 3 is an optimal format. It consists of 2 HEX encoded sequences of bits.
The first is the whole user region to which it is subscribed starting from 0:1 and going do W:H last.
Each cell if changed then the bit for it is 1, otherwise 0.
The other value contains the actual values (0 or 1) for the changed bits in the bitmask in the first HEX value.
Round the HEX values to 8 bits (i.e. one 16 bit number 0..F).
Bitmasks are always low-endian (means starting from bits 0 to 3 and then in next HEX digit).
```json
{
  "type": "update",
  "requestId": 1,
  "frameId": 42,
  "format": 3,
  "changes": [
    "013456789ABCDEF...",
    "01345678..."
  ]
}
```

Format 4 sends the complete subscribed region as one HEX encoded bitmask. The
cells are ordered row by row, from the region's top-left cell at index 0 to its
bottom-right cell at index `width * height - 1`. A set bit means the cell is
alive; a clear bit means it is dead. Unlike format 3, the mask contains every
cell in the region, including cells that are dead or whose state did not change.
The mask contains `(width * height + 3) / 4` HEX digits. Bits are low-endian
within each digit: bit 0 is the first cell, bit 1 the second, bit 2 the third,
and bit 3 the fourth. HEX digits are uppercase.

```json
{
  "type": "update",
  "requestId": 1,
  "frameId": 42,
  "format": 4,
  "changes": "013456789ABCDEF..."
}
```

| Field | Type | Description |
|---|---|---|
| `type` | string | `update` |
| `requestId` | integer | Identifier of the subscription that produced this update |
| `frameId` | integer | Server-generated identifier for this update frame |
| `changes` | array/string | Cells whose state changed for formats 1–3, or the full-region bitmask for format 4 |
| `changes[].x` | integer | Absolute world X coordinate |
| `changes[].y` | integer | Absolute world Y coordinate |
| `changes[].alive` | boolean | Cell's new state |

Only changed cells inside the client's subscribed region are sent.

Updates contain both alive and dead cell changes. The client should set each cell to the supplied state rather than toggle it.

### Input: update acknowledgment

**Direction:** Client → Server

After receiving an `update`, the client must acknowledge the frame using its `frameId`.

```json
{
  "type": "ack",
  "frameId": 42
}
```

## 7. Unsubscribe

**Direction:** Client → Server  
**Purpose:** Remove the connection's active region subscription.

### Input

```json
{
  "type": "unsubscribe"
}
```

### Output

**Direction:** Server → Client

```json
{
  "type": "unsubscribed"
}
```

After unsubscription, the server sends no further cell updates to that connection until it subscribes again.

## 8. Application-level ping / pong

**Direction:** Client → Server  
**Purpose:** Application-level heartbeat.

### Input

```json
{
  "type": "ping"
}
```

### Output

**Direction:** Server → Client

```json
{
  "type": "pong"
}
```

This is a JSON application message, not a WebSocket protocol-level ping frame.

## 9. Errors

**Direction:** Server → Client  
**Trigger:** The server receives invalid JSON, an invalid command, or invalid subscription parameters.

### Output

```json
{
  "type": "error",
  "message": "Invalid region"
}
```

Examples of errors include:

- Invalid JSON.
- Invalid or missing `requestId`.
- Invalid region coordinates or dimensions.
- Unknown command.

## 10. Connection closed

**Direction:** Client ↔ Server  
**Trigger:** Either endpoint closes the WebSocket connection.

The server removes the connection and its subscription when the socket closes. There is no JSON response for a normal WebSocket close event.

## Event summary

| Event | Direction | Description |
|---|---|---|
| `connected` | Server → Client | Connection established; includes world dimensions |
| `subscribe` | Client → Server | Subscribe to a rectangular region |
| `newlife` | Client → Server | Create a set of live cells at an origin |
| `save` | Client → Server | Store the current lifeforms in the server's save file |
| `load` | Client → Server | Load lifeforms from the server's save file |
| `subscribed` | Server → Client | Subscription acknowledged |
| `snapshot` | Server → Client | Initial state of the subscribed region |
| `update` | Server → Client | Incremental cell changes |
| `ack` | Client → Server | Acknowledge receipt of an update frame |
| `unsubscribe` | Client → Server | Remove active subscription |
| `unsubscribed` | Server → Client | Unsubscription acknowledged |
| `ping` | Client → Server | Application-level heartbeat |
| `pong` | Server → Client | Heartbeat response |
| `error` | Server → Client | Command or validation error |

## Subscription lifecycle

1. The WebSocket connection opens.
2. The server sends `connected`.
3. The client sends `subscribe` with a region and `requestId`.
4. The server sends `subscribed`.
5. The server sends the initial `snapshot`.
6. The server sends `update` messages as cells change in that region.
7. When the user navigates, the client sends another `subscribe` with a new region. This replaces the previous subscription.
8. On disconnect, the server removes the connection and its subscription.

## Implementation notes and reliability recommendations

The following are important protocol guarantees to establish for a production implementation:

1. **Subscription correlation:** Include `requestId` in every `snapshot` and `update`. The client should ignore messages belonging to an older subscription.
2. **Snapshot/update ordering:** Ensure the snapshot represents a well-defined point in time and that updates are not lost or applied before the snapshot. One approach is to buffer updates while the snapshot is being installed, then apply them in order.
3. **Reconnect synchronization:** After reconnecting, the client should subscribe again and receive a fresh snapshot. It should not assume it received updates while disconnected.
4. **Snapshot semantics:** A snapshot lists alive cells only; all omitted cells in the requested region are dead.
5. **Update semantics:** An update gives the new state of each changed cell. It is not a toggle instruction.
6. **World boundaries:** The current example server uses a bounded world. Coordinates outside its bounds are treated as dead by the simulation; the server's subscription validation and snapshot behavior should be kept consistent with that policy.

## Current example server defaults

| Setting | Value |
|---|---|
| HTTP port | `3003` |
| WebSocket path | `/ws` |
| WebSocket URL | `ws://localhost:3003/ws` |
| World size | `300 × 200` |
| Simulation interval | `200 ms` |
| Snapshot contents | Alive cells only |
| Update contents | Changed cells only |
