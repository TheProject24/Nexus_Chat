<div align="center">
  <img src="https://img.shields.io/badge/Status-Work_in_Progress-1f6feb?style=for-the-badge" alt="Status" />
  <img src="https://img.shields.io/badge/Go-1.26+-00ADD8?style=for-the-badge&logo=go" alt="Go Version" />
  <img src="https://img.shields.io/badge/WebSocket-Gorilla-111111?style=for-the-badge" alt="WebSocket" />
  <img src="https://img.shields.io/badge/Redis_API-go--redis-red?style=for-the-badge&logo=redis" alt="Redis API" />

  <h1>Nexus Chat</h1>
  <p><b>Multi-room WebSocket chat gateway in Go with Redis-compatible pub/sub and room history.</b></p>
</div>

`Nexus Chat` is a Go server that accepts WebSocket clients, lets them join named rooms, publishes room events through a Redis-compatible backend, and replays recent room history when a client joins.

The codebase currently contains the Go gateway and a browser tester. The external message store is expected to be reachable through `TITAN_KV_ADDR`, but the Titan KV source is not present in this repository.

## Current State

What is implemented today:

- WebSocket endpoint at `/ws`
- Room join and leave flow
- Broadcast of room-scoped JSON frames through Redis pub/sub
- Replay of the last 50 room messages on join
- Health endpoint at `/health`
- Room summary endpoint at `/rooms`
- Browser test client in `tester.html`

What is important to know before running it:

- The gateway expects a Redis-compatible server at `127.0.0.1:6379` by default.
- `docker-compose.yml` and `Dockerfile` are out of sync with the current repository layout.
- The current WebSocket upgrader allows all origins.
- Any frame type other than `join`, `leave`, or `ping` is treated as a room event and published if the client already joined that room.

## Repository Layout

```text
.
├── cmd/server/main.go          # HTTP server and WebSocket entrypoint
├── internal/client/client.go   # WebSocket client lifecycle
├── internal/client/hub.go      # Room state, pub/sub fan-out, history replay
├── tester.html                 # Manual browser-based tester
├── Dockerfile                  # Present, but currently mismatched to source layout
├── docker-compose.yml          # Present, but references missing directories
└── prd.txt                     # Product requirements draft
```

## Architecture

```mermaid
graph TD
    A[WebSocket Client] -->|JSON frames| B[/ws]
    B --> C[Client ReadPump]
    C --> D[Hub.Register / Hub.Unregister / Hub.Broadcast]
    D --> E[(Redis-compatible backend)]
    E --> F[Room subscriber goroutine]
    F --> G[Hub.TitanMessages]
    G --> H[Client WritePump]
    H --> A

    I[/health] --> D
    J[/rooms] --> D
```

## Runtime Behavior

### Connection Model

- Each WebSocket connection becomes a `Client`.
- Every client gets:
  - a generated `user_xxxx` identifier
  - a buffered outbound `Send` channel
  - a local map of joined rooms
- Two goroutines are started per client:
  - `ReadPump()` for inbound frames
  - `WritePump()` for outbound frames and keepalive pings

### Hub Model

- `Hub.Run()` is the single serialized event loop for room membership and message flow.
- A room is created lazily on first join.
- The first join to a room starts a Redis subscription goroutine for that room.
- On join, the server loads up to 50 stored messages from `history:<room>` and sends them to the new client.
- On publish, the server:
  - sends the payload to the backend pub/sub channel named after the room
  - stores the payload in `history:<room>`
  - trims history to 50 entries

## WebSocket Protocol

The gateway expects UTF-8 JSON frames.

### Join a Room

```json
{
  "type": "join",
  "room": "general"
}
```

### Leave a Room

```json
{
  "type": "leave",
  "room": "general"
}
```

### Send a Room Event

Any non-`join` / non-`leave` / non-`ping` type is treated as a publishable room event.

```json
{
  "type": "message",
  "room": "general",
  "body": "hello from nexus chat",
  "message_id": "optional-client-id"
}
```

Notes:

- `body` is parsed as raw JSON, so it can be a string, object, array, or other valid JSON value.
- The raw incoming frame is what gets published and stored.
- The client must already be in the room or the server returns an error frame.

### Ping / Pong

Client:

```json
{
  "type": "ping"
}
```

Server:

```json
{
  "type": "pong"
}
```

### Error Frames

Example:

```json
{
  "type": "error",
  "code": "NOT_IN_ROOM",
  "message": "Client attempting to broadcast to a room they have not joined",
  "room": "general"
}
```

Current error codes in code:

- `INVALID_JSON`
- `MISSING_ROOM`
- `NOT_IN_ROOM`
- `BODY_TOO_LONG`

## HTTP Endpoints

| Method | Path      | Purpose |
| ------ | --------- | ------- |
| `GET`  | `/ws`     | WebSocket upgrade endpoint |
| `GET`  | `/health` | Returns gateway status, backend reachability, active room count, active client count |
| `GET`  | `/rooms`  | Returns room names and connected client counts |

### Example `/health` Response

```json
{
  "status": "ok",
  "titan_kv": "connected",
  "active_rooms": 2,
  "active_clients": 5
}
```

### Example `/rooms` Response

```json
{
  "rooms": [
    { "name": "general", "clients": 3 },
    { "name": "random", "clients": 2 }
  ]
}
```

## Running Locally

### 1. Start a Redis-compatible backend

The server uses the Redis protocol through `github.com/redis/go-redis/v9`. If Titan KV implements that surface, point the gateway at it. Plain Redis should also satisfy the current code path.

Default backend address:

```bash
127.0.0.1:6379
```

### 2. Start the gateway

```bash
go run ./cmd/server
```

Optional environment variables:

```bash
PORT=8080
TITAN_KV_ADDR=127.0.0.1:6379
```

### 3. Open the tester

Use [`tester.html`](./tester.html) in a browser and connect to:

```text
ws://localhost:8080/ws
```

## Design Notes

The code has a few strong implementation choices worth preserving:

- Single hub event loop avoids concurrent map mutation in room state.
- Buffered outbound channels provide basic backpressure isolation.
- Room history replay gives new clients immediate context.
- Health and room inspection endpoints make local debugging simpler.

## Known Gaps

These are part of the program's current state and should be treated as active follow-up work:

- `docker-compose.yml` references `./titan_kv` and `./nexus-chat`, which do not exist in this repository.
- `Dockerfile` builds `main.go` from the repo root, but the actual entrypoint is `cmd/server/main.go`.
- `CheckOrigin` currently returns `true` for every request.
- Empty-room cleanup in the normal unregister path removes the room map entry, but does not cancel and remove the corresponding subscriber context.
- There are no tests in the repository yet.

## Companion HTML Guide

A richer interactive project guide is included at [`nexus-chat-overview.html`](./nexus-chat-overview.html). It covers the same system details with architecture visuals, protocol walkthroughs, and current-state callouts.
