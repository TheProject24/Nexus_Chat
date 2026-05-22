# --- Stage 1: The Compiler ---
    FROM golang:1.23-alpine AS builder
    
    WORKDIR /app
    
    # Copy dependency files first to utilize Docker's layer caching
    COPY go.mod go.sum ./
    RUN go mod download
    
    # Copy the rest of the source code
    COPY . .
    
    # Compile a static, independent binary with network optimizations and debugging symbols stripped
    RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o nexus-chat main.go
    
    # --- Stage 2: The Production Runtime ---
    FROM alpine:3.20
    
    WORKDIR /app
    
    # Copy the lightweight executable from the builder stage
    COPY --from=builder /app/nexus-chat .
    
    # Expose the HTTP/Websocket port
    EXPOSE 8080
    
    # Launch the gateway
    CMD ["./nexus-chat"]