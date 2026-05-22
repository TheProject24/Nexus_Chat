// Package main is the entry point for the Nexus Chat Gateway application.
// It initializes the HTTP server, sets up routing for health checks and WebSocket
// connections, and starts listening for incoming requests.
package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"

	"github.com/TheProject24/nexus-chat/internal/client"
	"github.com/redis/go-redis/v9"
)

// serveWs handles incoming HTTP requests and upgrades them to WebSocket connections.
// If the upgrade is successful, it initializes a new Client instance and spawns
// two goroutines to handle continuous reading (ReadPump) and writing (WritePump)
// for the connection.
func serveWs(hub *client.Hub, w http.ResponseWriter, r *http.Request) {
	// Upgrade the initial HTTP GET request to a WebSocket connection.
	conn, err := client.Upgrader.Upgrade(w, r, nil)
	if err != nil {
		slog.Error("failed to upgrade connection", "error", err)
		return
	}

	// Create a new client instance for the upgraded connection.
	c := client.NewClient(conn, hub)

	// Start a goroutine for client writes (sending messages to the client).
	go c.WritePump()
	// Start a goroutine for client reads (receiving messages from the client).
	go c.ReadPump()

	slog.Info("client connected", "client_id", c.ID)
}

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

	// Read the port from the environment variable or fallback to 8080.
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	titanAddr := os.Getenv("TITAN_KV_ADDR")
	if titanAddr == "" {
		titanAddr = "127.0.0.1:6379"
	}

	rdb := redis.NewClient(&redis.Options{
		Addr: titanAddr,
	})

	if err := rdb.Ping(context.Background()).Err(); err != nil {
		slog.Error("cannot ping titan kv", "addr", titanAddr, "error", err)
		os.Exit(1)
	}
	slog.Info("gateway paired with titan kv", "addr", titanAddr)

	// Initialize the central messaging hub and spin up its event loop in a background goroutine.
	hub := client.NewHub(rdb)
	go hub.Run()

	// Define a health check endpoint, useful for load balancers or container orchestration.
	http.HandleFunc("/health", hub.HandleHealth)
	http.HandleFunc("/rooms", hub.HandleRooms)

	// Register the WebSocket endpoint.
	http.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		serveWs(hub, w, r)
	})

	slog.Info("nexus chat gateway booting", "port", port)
	// Start the HTTP server. Block until the server crashes or gets terminated.
	if err := http.ListenAndServe(":"+port, nil); err != nil {
		slog.Error("server crash", "error", err)
		os.Exit(1)
	}
}