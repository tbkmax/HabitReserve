# syntax=docker/dockerfile:1

# Keep the readable patch tag beside the immutable multi-platform digest. See
# doc/container_verification.md for the required update and scan procedure.
FROM golang:1.25.7-alpine3.23@sha256:f6751d823c26342f9506c03797d2527668d095b0a15f1862cddb4d927a7a4ced AS builder

WORKDIR /app

# Download dependencies first (cached layer)
COPY go.mod go.sum* ./
RUN go mod download

# Copy source code and build statically linked binaries.
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -buildvcs=false -ldflags="-w -s" -o /app/bin/server ./cmd/server && \
    CGO_ENABLED=0 GOOS=linux go build -trimpath -buildvcs=false -ldflags="-w -s" -o /app/bin/admin ./cmd/admin && \
    CGO_ENABLED=0 GOOS=linux go build -trimpath -buildvcs=false -ldflags="-w -s" -o /app/bin/generate-dev-tls ./scripts/generate_dev_tls.go

FROM alpine:3.23.6@sha256:85fe1e81d6758c208f3e1eed4338a1997e19d4be002d4dd32d3100c9a8c010a0 AS runtime

# Install ca-certificates (needed for HTTPS calls) & tzdata (for timezones)
RUN apk --no-cache add ca-certificates tzdata

WORKDIR /app

RUN addgroup -g 1000 -S appuser && adduser -D -H -S -u 1000 -G appuser appuser
USER 1000:1000

FROM runtime AS admin

COPY --from=builder --chown=1000:1000 /app/bin/admin /app/admin
COPY --from=builder --chown=1000:1000 /app/web/admin /app/web/admin

EXPOSE 8081

ENTRYPOINT ["/app/admin"]

FROM runtime AS public

# The public image contains only its binary and public web assets.
COPY --from=builder --chown=1000:1000 /app/bin/server /app/server
COPY --from=builder --chown=1000:1000 /app/web/pages /app/web/pages
COPY --from=builder --chown=1000:1000 /app/web/static /app/web/static

EXPOSE 8080

ENTRYPOINT ["/app/server"]

# Docker-only helper used by the clean-host verification procedure. The caller
# overrides the numeric user to match the Linux host before writing certificates
# into a bind-mounted output directory.
FROM runtime AS certgen

COPY --from=builder --chown=1000:1000 /app/bin/generate-dev-tls /app/generate-dev-tls

ENTRYPOINT ["/app/generate-dev-tls"]

# This short-lived helper is the only root container in the topology. It has no
# network and receives only the capabilities required to copy a root-readable
# TLS key into a proxy-only volume, after which it exits.
FROM runtime AS tls-init

USER 0:0
COPY deploy/container/import-tls.sh /usr/local/bin/import-tls
RUN chmod 0555 /usr/local/bin/import-tls

ENTRYPOINT ["/usr/local/bin/import-tls"]
