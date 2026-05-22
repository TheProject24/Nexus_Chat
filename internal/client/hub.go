package client

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/redis/go-redis/v9"
)

type RoomSummary struct {
	Name string `json:"name"`
	Clients int	`json:"clients"`
}

type RoomsQueryResponse struct {
	Rooms []RoomSummary
}

type HealthQueryResponse struct {
	ActiveRooms int
	ActiveClients int
}

type HubQuery struct {
	RoomsResponseChan chan RoomsQueryResponse
	HealthResponseChan chan HealthQueryResponse
}

// ClientEvent represents an action (like join/leave) performed by a Client in a specific Room.
type ClientEvent struct {
	// Client is the websocket client initiating the event.
	Client *Client
	// Room is the identifier for the chat room.
	Room string
}

// BroadcastEvent holds a message payload that needs to be distributed to all clients in a specific Room.
type BroadcastEvent struct {
	// Room is the target chat room to broadcast the message to.
	Room string
	// Payload is the raw byte content of the message.
	Payload []byte
}

// Hub maintains the set of active clients grouped by room and broadcasts messages to the clients.
type Hub struct {
	// Rooms maps room identifiers to a set of active clients in that room.
	Rooms map[string]map[*Client]bool

	// Register is a channel used to add clients to a room.
	Register chan *ClientEvent
	// Unregister is a channel used to remove clients from a room.
	Unregister chan *ClientEvent
	// Broadcast is a channel used to send messages to all clients within a specific room.
	Broadcast chan *BroadcastEvent

	TitanMessages chan *BroadcastEvent
	Queries chan HubQuery

	Rdb *redis.Client

	CancelSubs map[string]context.CancelFunc
}

// NewHub initializes and returns a new Hub instance.
func NewHub(rdb *redis.Client) *Hub {
	return &Hub{
		Rooms:      	make(map[string]map[*Client]bool),
		Register:   	make(chan *ClientEvent),
		Unregister:   	make(chan *ClientEvent),
		Broadcast:  	make(chan *BroadcastEvent),
		TitanMessages: 	make(chan *BroadcastEvent),
		Queries:		make(chan HubQuery),
		Rdb:			rdb,
		CancelSubs: 	make(map[string]context.CancelFunc),
	}
}

// Run starts the core routing loop for the hub. It listens for incoming events (register, unregister, broadcast)
// and handles them serially to prevent race conditions when accessing the Rooms map.
func (h *Hub) Run() {
	slog.Info("hub event routing loop activated")
	ctx := context.Background()

	for {
		select {
			case event := <-h.Register:
			// If the room doesn't exist yet, initialize it.
			if h.Rooms[event.Room] == nil {
				h.Rooms[event.Room] = make(map[*Client]bool)
				subCtx, cancel := context.WithCancel(ctx)
				h.CancelSubs[event.Room] = cancel
				go h.startRoomSubscriber(subCtx, event.Room)
			}

			// Add the client to the room's set in the hub.
			h.Rooms[event.Room][event.Client] = true
			// Track the room membership on the client instance as well.
			event.Client.Rooms[event.Room] = true
			slog.Info("client registered", "client_id", event.Client.ID, "room", event.Room)

			historyKey := "history:" + event.Room
			messages, err := h.Rdb.LRange(ctx, historyKey, 0, 49).Result()
			if err != nil && err != redis.Nil {
				slog.Error("failed to fetch room history", "room", event.Room, "error", err)
			} else {
				for i := len(messages) - 1; i >= 0; i-- {
					event.Client.Send <- []byte(messages[i])
				}
			}

			case event := <-h.Unregister:
			// Ensure the room exists before attempting to remove a client.
			if clients, exists := h.Rooms[event.Room]; exists {
				// Verify the client is actually in the room.
				if _, clientExists := clients[event.Client]; clientExists {
					// Remove the client from the room set.
					delete(clients, event.Client)
					// Remove the room from the client's tracked memberships.
					delete(event.Client.Rooms, event.Room)
					slog.Info("client unregistered", "client_id", event.Client.ID, "room", event.Room)

					// If the room is now empty, delete it to prevent memory leaks.
					if len(clients) == 0 {
						delete(h.Rooms, event.Room)
						slog.Info("room emptied and cleaned up", "room", event.Room)
					}
				}
			}
		
			case event := <-h.Broadcast:

			err := h.Rdb.Publish(ctx, event.Room, event.Payload).Err()
			if err != nil {
				slog.Error("titan kv publish error", "room", event.Room, "error", err)
			}

			pipe := h.Rdb.Pipeline()
			historyKey := "history:" + event.Room
			pipe.LPush(ctx, historyKey, event.Payload)
			pipe.LTrim(ctx, historyKey, 0, 49)

			_, err = pipe.Exec(ctx)
			if err != nil {
				slog.Error("titan kv pipeline history error", "room", event.Room, "error", err)
			}

			case event := <-h.TitanMessages:
				clients := h.Rooms[event.Room]
				for client := range clients {
					select {
						case client.Send <- event.Payload:
						default:
							h.roomsCleanup(client)
					}
				}
			
			case query := <-h.Queries:
				if query.RoomsResponseChan != nil {
					summaries := make([]RoomSummary, 0, len(h.Rooms))
					for roomName, clientMap := range h.Rooms {
						summaries = append(summaries, RoomSummary{
							Name:    roomName,
							Clients: len(clientMap),
						})
					}
					query.RoomsResponseChan <- RoomsQueryResponse{Rooms: summaries}
				}

				if query.HealthResponseChan != nil {
					totalClients := 0
					for _, clientMap := range h.Rooms {
						totalClients += len(clientMap)
					}
					query.HealthResponseChan <- HealthQueryResponse{
						ActiveRooms: len(h.Rooms),
						ActiveClients: totalClients,
					}
				}
		}
	}
}

func (h *Hub) startRoomSubscriber(ctx context.Context, room string) {
	pusub := h.Rdb.Subscribe(ctx, room)
	defer pusub.Close()

	slog.Info("room subscriber activated", "room", room)
	ch := pusub.Channel()

	for {
		select {
		case <-ctx.Done():
			slog.Info("room subscriber exiting", "room", room)
			return
		case msg, ok := <- ch:
			if !ok {
				return
			}

			h.TitanMessages <- &BroadcastEvent{
				Room: room,
				Payload: []byte(msg.Payload),
			}
		}
	}
}


func (h *Hub) roomsCleanup(client *Client) {
	close(client.Send)
	client.Conn.Close()
	for room := range client.Rooms {
		if clients, exists := h.Rooms[room]; exists {
			delete(clients, client)
			if len(clients) == 0 {
				if cancel, found := h.CancelSubs[room]; found {
					cancel()
					delete(h.CancelSubs, room)
				}
				delete(h.Rooms, room)
			}
		}
	}
	slog.Info("client purged from system state", "client_id", client.ID)
}

func (h *Hub) HandleHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	titanStatus := "connected"
	if err := h.Rdb.Ping(ctx).Err(); err != nil {
		titanStatus = "disconnected"
		slog.Warn("Operational Health detected Titan KV disconnect", "error", err)
	}

	responseChan := make(chan HealthQueryResponse, 1)
	h.Queries <- HubQuery{HealthResponseChan: responseChan}

	select {
	case stats := <-responseChan:
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"status": "ok",
			"titan_kv": titanStatus,
			"active_rooms": stats.ActiveRooms,
			"active_clients": stats.ActiveClients,
		})

	case <- time.After(2 * time.Second):
		slog.Error("Healthcheck timed out waiting for the hub response loop")
		w.WriteHeader(http.StatusServiceUnavailable)
		json.NewEncoder(w).Encode(map[string]string{"status": "error", "message": "hub timeout"})
	}
}

func (h *Hub) HandleRooms(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	responseChan := make(chan RoomsQueryResponse, 1)
	h.Queries <- HubQuery{RoomsResponseChan: responseChan}

	select {
	case data := <- responseChan:
		w.WriteHeader(http.StatusOK)

		json.NewEncoder(w).Encode(map[string]interface{}{
			"rooms": data.Rooms,
		})
		slog.Debug("Active rooms catalog retrieved", "count", len(data.Rooms))

	case <- time.After(2 * time.Second):
		slog.Error("Rooms request timed out waiting for Hub response loop")
		w.WriteHeader(http.StatusServiceUnavailable)
		json.NewEncoder(w).Encode(map[string]string{"error": "timeout fetching rooms state"})
	}
}