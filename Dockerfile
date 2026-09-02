# -----------------------------
# Stage 1: Build binary
# -----------------------------
FROM golang:1.25-alpine AS builder

WORKDIR /app

# Download dependencies first (cached layer)
COPY go.mod go.sum* ./
RUN go mod download

# Copy source code and build statically linked binary
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-w -s" -o /app/bin/server ./cmd/server

# -----------------------------
# Stage 2: Minimal runtime image
# -----------------------------
FROM alpine:3.20

# Install ca-certificates (needed for HTTPS calls) & tzdata (for timezones)
RUN apk --no-cache add ca-certificates tzdata

WORKDIR /app

# Run as non-root user for security
RUN adduser -D -u 1000 appuser
USER appuser

# Copy only the compiled binary and static assets (if needed)
COPY --from=builder /app/bin/server /app/server
COPY --from=builder /app/html /app/html

EXPOSE 8080

ENTRYPOINT ["/app/server"]