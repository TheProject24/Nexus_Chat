<div align="center">
  <img src="https://img.shields.io/badge/Status-Active-success?style=for-the-badge" alt="Status" />
  <img src="https://img.shields.io/badge/Go-1.23-00ADD8?style=for-the-badge&logo=go" alt="Go Version" />
  <img src="https://img.shields.io/badge/Rust-Titan_KV-DEA584?style=for-the-badge&logo=rust" alt="Rust" />
  <img src="https://img.shields.io/badge/Docker-Ready-2496ED?style=for-the-badge&logo=docker" alt="Docker" />
  
  <h1>🌌 Nexus Chat</h1>
  <p><b>A State-of-the-Art, High-Performance WebSocket Gateway & Pub/Sub Chat Engine</b></p>
</div>

<br />

Welcome to **Nexus Chat**, an investor-ready, highly-concurrent systems engineering project demonstrating production-grade event-driven architecture.

Nexus Chat isn't just another messaging abstraction—it is a purpose-built, bare-metal integration using two distinct technologies working in perfect synchronization: a **Go-powered WebSocket Gateway** handling thousands of localized connections and **Titan KV**, a custom high-octane Rust-based Key-Value store acting as the persistent pub/sub messaging backbone.

---

## 🚀 The Differentiator

Nexus Chat heavily diverges from typical "hello-world" socket apps by deliberately replacing off-the-shelf message brokers (Kafka, RabbitMQ, traditional Redis) with **Titan KV**—a highly tailored, RESP-compatible messaging store built from scratch in Rust. This end-to-end stack ownership demonstrates profound mastery of networked systems, real estate optimizations, concurrent data routing, and multi-service orchestration.

---

## ✨ Core Features

- ⚡ **Idiomatic Go Concurrency**: Deep leveraging of Goroutines, non-blocking channels, and the "Hub" pattern to process concurrent connections without global mutex bottlenecks.
- 📦 **Titan KV Integration**: A meticulously bound connection to a Rust-based, RESP-speaking KV engine processing high-throughput `PUBLISH`, `SUBSCRIBE`, and decoupled historical messaging events.
- 🚪 **Dynamic Multi-Room Scaling**: Ephemeral chat room generation dynamically reacting to client intents. Join, leave, or securely broadcast isolation per-namespace.
- 🛡️ **Defensive Engineering via Backpressure**: Send-buffers enforcing active disconnects on "slow consumer" peers, preventing single malicious actors from halting the pub/sub loop.
- 🐳 **Containerized & Reproducible**: Bundled into an ultra-lean Alpine Docker artifact alongside Titan KV. Deploy globally in exactly one command: `docker-compose up`.
- 📡 **Built-In Telemetry & Health Diagnostics**: Fully self-aware gateway with `HTTP 200 /health` checks and real-time room topography via `/rooms`.

---

## 🏗️ System Architecture

Nexus is modeled as a two-tier microservice:

1. **The Gateway (Go)**: Upgrades standard HTTP connections to WebSockets, spinning up isolated Read/Write pumps per client. It centralizes cross-room event distributions inside a single monolithic Hub routing loop.
2. **The Backbone (Rust/Titan KV)**: Persists long-tailed chat history and maps pub-sub fanouts dynamically. Whenever a user enters a previously untouched room, a Go subscription pipeline establishes a long-polling sink from Titan KV.

```mermaid
graph TD
    Client1[Client A: websocat] -->|ws:// JSON| GoGW(Go WebSocket Gateway)
    Client2[Client B: Next.js UI] -->|ws:// JSON| GoGW

    subgraph Go Gateway Container
        GoGW -->|Upgrade| ReadPump(Read Pump: routine)
        GoGW -->|Broadcast| Hub(Central Hub Router)
        Hub -->|Push| WritePump(Write Pump: routine)
    end

    Hub -->|PUBLISH room:general| Titan(Titan KV)
    Titan -->|SUBSCRIBE room:general| Hub

    subgraph Titan KV Container (Rust)
        Titan(Titan KV TCP socket :6379)
    end
```

---

## 🛠️ Getting Started

### Prerequisites

- Docker and Docker Compose (v3.8+)
- Or Go 1.23+ if running strictly bare-metal without Titan KV bridging.

### Universal Launch (Recommended)

Boot the entire distributed system locally in sub-seconds:

```bash
$ docker-compose up --build -d
```

Nexus Chat will be actively streaming over port `8080`, and Titan KV handles bridging over `6379`.

---

## 📖 The Protocol (WebSocket JSON Framing)

All communication through the WS pipe expects strict UTF-8 encoded, well-formatted JSON boundaries to prevent malformed traffic attacks.

#### 1. Joining a Room

```json
{
  "type": "join",
  "room": "general"
}
```

#### 2. Sending a Message

```json
{
  "type": "message",
  "room": "general",
  "body": "State-of-the-art systems design right here."
}
```

#### 3. Client Receives Broadcast

```json
{
  "type": "message",
  "room": "general",
  "body": "State-of-the-art systems design right here.",
  "timestamp": "..."
}
```

#### 4. Error Responses

Nexus is strictly fault-tolerant. Invalid layouts securely kick back an isolation error frame:

```json
{
  "type": "error",
  "code": "BODY_TOO_LONG",
  "message": "body exceeds 2048 characters",
  "room": "general"
}
```

---

## 🚦 System API Endpoints

Alongside `ws://`, the Gateway serves localized REST monitoring hooks:

| Method | Endpoint  | Purpose                                                                     |
| ------ | --------- | --------------------------------------------------------------------------- |
| `GET`  | `/health` | Ensures Go is connected to Rust and returns active footprint mapping.       |
| `GET`  | `/rooms`  | Iterates the localized internal maps mapping Client capacities per channel. |
| `GET`  | `/ws`     | The Upgrade interceptor entry point.                                        |

---

## 🔬 Deep Dive: The Data Flow Security

- **Concurrent Hub Mapping:** The hub serializes requests. Concurrent map writes are lethal in Go; Nexus handles this by pipelining map additions/removals into sequential `<-register` and `<-unregister` channel reads safely abstracted off the global goroutine context.
- **Leak Mitigation Cleanup:** Once a room is barren (zero overlapping connected sockets), Nexus identifies the namespace waste and instantly dispatches a `context.Context` cancel, severing the subscription string mapped to Titan, preventing localized RAM swelling.

---

<div align="center">
  <i>Built with high-performance discipline. Ready for massive scale.</i>
</div>
