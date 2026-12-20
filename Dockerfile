
# Build stage
FROM golang:1.24-alpine AS builder

WORKDIR /app

# Install dependencies
COPY go.mod go.sum ./
RUN go mod download

# Copy source code
COPY . .

# Build binary
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /app/go-backend .

# Runtime stage
FROM alpine:3.21

WORKDIR /app

# Install CA certificates
RUN apk --no-cache add ca-certificates

# Copy compiled binary
COPY --from=builder /app/go-backend .
COPY --from=builder /app/config ./config

# Application port
EXPOSE 3003

# Run application
CMD ["./go-backend"]
