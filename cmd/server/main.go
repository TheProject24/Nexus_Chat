package main

import (
	"log"
	"net/http"
	"os"

	"github.com/TheProject24/nexus-chat/internal/client"
)

func serveWs(w http.ResponseWriter, r *http.Request) {
	conn, err := client.Upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("Failed to upgrade connection: %v", err)
		return
	}

	c := client.NewClient(conn)

	go c.WritePump()
	go c.ReadPump()

	log.Println("New Client connected successfully via WebSocket")
}

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	http.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"status": "ok}`))
	})

	http.HandleFunc("/ws", serveWs)

	log.Printf("Nexus Chat Gateway booting on port %s...", port)
	if err := http.ListenAndServe(":"+port, nil); err != nil {
		log.Fatalf("Server crash: %v", err)
	}
}