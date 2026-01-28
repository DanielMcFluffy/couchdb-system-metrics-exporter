# syntax=docker/dockerfile:1

# =============================================================================
# Build stage
# =============================================================================
FROM --platform=$BUILDPLATFORM golang:1.23.9-alpine AS build

# TARGETARCH is automatically set by Docker BuildKit (amd64, arm64, etc.)
ARG TARGETOS=linux
ARG TARGETARCH

WORKDIR /app

# Install ca-certificates for HTTPS requests
RUN apk --no-cache add ca-certificates

# Download dependencies (cached layer)
COPY go.mod go.sum ./
RUN go mod download && go mod verify

# Copy source code
COPY . .

# Build the binary for the target architecture
# CGO_ENABLED=0 for static binary
# -ldflags="-w -s" to strip debug info for smaller binary
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -ldflags="-w -s" -o /couchdb-system-metrics-exporter .

# =============================================================================
# Test stage (optional - run with: docker build --target=test .)
# =============================================================================
FROM build AS test
RUN go test -v ./...

# =============================================================================
# Release stage
# =============================================================================
FROM alpine:3.20 AS release

WORKDIR /

# Install ca-certificates for HTTPS requests (if needed for future features)
RUN apk --no-cache add ca-certificates

# Copy binary from build stage
COPY --from=build /couchdb-system-metrics-exporter /couchdb-system-metrics-exporter

# Create non-root user for security
RUN addgroup -g 1000 appgroup && \
    adduser -u 1000 -G appgroup -D appuser

USER appuser:appgroup

# Expose metrics port
EXPOSE 9984

# Health check
HEALTHCHECK --interval=30s --timeout=5s --start-period=5s --retries=3 \
    CMD wget --no-verbose --tries=1 --spider http://localhost:9984/health || exit 1

ENTRYPOINT ["/couchdb-system-metrics-exporter"]
