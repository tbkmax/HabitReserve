# syntax=docker/dockerfile:1

# Keep the readable patch tag beside the immutable multi-platform digest. See
# doc/container_verification.md for the required update and scan procedure.
FROM golang:1.26.10-alpine3.23@sha256:107301490755aa2ea1b0b43788b6e62cff2faae45a538028b193becc06aaffba AS builder

WORKDIR /app

# Download dependencies first (cached layer)
COPY go.mod go.sum* ./
RUN go mod download

# Copy source code and build statically linked binaries.
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -buildvcs=false -ldflags="-w -s" -o /app/bin/server ./cmd/server && \
    CGO_ENABLED=0 GOOS=linux go build -trimpath -buildvcs=false -ldflags="-w -s" -o /app/bin/admin ./cmd/admin && \
    CGO_ENABLED=0 GOOS=linux go build -trimpath -buildvcs=false -ldflags="-w -s" -o /app/bin/generate-dev-tls ./scripts/generate_dev_tls.go

# Refresh the pinned unprivileged Nginx base to the current Alpine security
# packages. The resulting repository image is rebuilt and vulnerability-scanned
# for every release.
FROM nginxinc/nginx-unprivileged:1.30.3-alpine3.23@sha256:b3f2436575bd5be7386518084d842dac414ab4962712afa31e99e0942a56e3b2 AS proxy

USER 0:0
RUN apk upgrade --no-cache
USER 101:101

# The official PostgreSQL image currently embeds gosu built with an obsolete Go
# standard library. Keep its entrypoint contract while replacing that helper
# with a small, statically linked C privilege-drop implementation.
FROM alpine:3.23.6@sha256:85fe1e81d6758c208f3e1eed4338a1997e19d4be002d4dd32d3100c9a8c010a0 AS su-exec-builder

RUN apk add --no-cache build-base
COPY deploy/container/su-exec.c /tmp/su-exec.c
RUN cc -O2 -static -s -o /usr/local/bin/su-exec /tmp/su-exec.c

FROM postgres:16.15-alpine3.23@sha256:621a761097839bdb50207afd6b87a72f38e2d718dd46c3d744828d8917c4f1e0 AS database

RUN apk upgrade --no-cache && \
    sed -i 's/exec gosu postgres/exec su-exec postgres/' /usr/local/bin/docker-entrypoint.sh && \
    ! grep -q 'exec gosu postgres' /usr/local/bin/docker-entrypoint.sh && \
    rm -f /usr/local/bin/gosu
COPY --from=su-exec-builder /usr/local/bin/su-exec /usr/local/bin/su-exec
RUN chmod 0555 /usr/local/bin/su-exec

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
