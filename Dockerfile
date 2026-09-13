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
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-w -s" -o /app/bin/server ./cmd/server && \
    CGO_ENABLED=0 GOOS=linux go build -ldflags="-w -s" -o /app/bin/admin ./cmd/admin

# -----------------------------
# Stage 2: Minimal runtime image
# -----------------------------
FROM alpine:3.20 AS runtime

# Install ca-certificates (needed for HTTPS calls) & tzdata (for timezones)
RUN apk --no-cache add ca-certificates tzdata

WORKDIR /app

# Run as non-root user for security
RUN adduser -D -u 1000 appuser
USER appuser

FROM runtime AS admin

COPY --from=builder /app/bin/admin /app/admin
COPY --from=builder /app/web/admin /app/web/admin

EXPOSE 8081

ENTRYPOINT ["/app/admin"]

FROM runtime AS public

# Copy only the compiled binary and static assets (if needed)
COPY --from=builder /app/bin/server /app/server
COPY --from=builder /app/web/pages /app/web/pages
COPY --from=builder /app/web/static /app/web/static

EXPOSE 8080

ENTRYPOINT ["/app/server"]
