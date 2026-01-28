# CouchDB System Metrics Exporter

A Prometheus exporter for CouchDB `/_node/{node}/_system` metrics. Designed to run as a sidecar container alongside CouchDB pods in Kubernetes.

## Overview

This exporter:
- Scrapes CouchDB's `/_node/{node}/_system` endpoint
- Scrapes CouchDB's `/_active_tasks` endpoint for active compaction task progress
- Converts JSON metrics to Prometheus format
- Auto-discovers the CouchDB node name via `/_membership` endpoint
- Exposes metrics on `/metrics` endpoint for Prometheus/VictoriaMetrics to scrape
- Adds common labels for pod identification in Kubernetes

## Features

- **Auto Node Discovery**: Automatically discovers the CouchDB node name by matching the `HOSTNAME` environment variable against the `/_membership` response
- **Kubernetes Native**: Designed for sidecar deployment with proper labels for multi-pod identification
- **Health Checks**: Provides `/health` and `/ready` endpoints for Kubernetes probes
- **Lightweight**: Small binary size with minimal dependencies
- **Multi-Architecture**: Supports both `linux/amd64` and `linux/arm64`

## Supported Architectures

| Architecture | Platform | Description |
|--------------|----------|-------------|
| `linux/amd64` | x86-64 | Standard Intel/AMD servers |
| `linux/arm64` | ARM64 | AWS Graviton, Apple Silicon (M1/M2/M3), ARM servers |

## Configuration

Configuration is done via environment variables:

| Variable | Description | Default |
|----------|-------------|---------|
| `COUCHDB_URL` | CouchDB URL with optional credentials (see below) | `http://localhost:5984` |
| `LISTEN_ADDR` | Address to listen on | `:9984` |
| `HOSTNAME` | Pod hostname (auto-set by K8s) | (required for node discovery) |
| `POD_NAME` | Kubernetes pod name | Falls back to `HOSTNAME` |
| `NAMESPACE` | Kubernetes namespace | `default` |
| `CLUSTER_NAME` | Custom cluster identifier | `default` |
| `HTTP_TIMEOUT` | HTTP client timeout for a single request | `10s` |
| `FETCH_MAX_RETRIES` | Maximum retry attempts for failed CouchDB requests | `3` |
| `FETCH_RETRY_DELAY` | Base delay between retries (exponential backoff) | `500ms` |
| `SCRAPE_TIMEOUT` | Maximum total time for a scrape including all retries | `30s` |

### Retry Behavior

The exporter automatically retries failed requests to CouchDB for transient errors:

**Retryable errors (will retry):**
- HTTP 502, 503, 504 (Bad Gateway, Service Unavailable, Gateway Timeout)
- Connection refused/reset
- Network timeouts (`context deadline exceeded`)
- DNS resolution failures

**Non-retryable errors (fail immediately):**
- HTTP 401, 403 (authentication issues)
- HTTP 404 (wrong endpoint)
- HTTP 400 (bad request)
- JSON parsing errors

**Exponential backoff:**
- Attempt 1: immediate
- Attempt 2: wait 500ms
- Attempt 3: wait 1s
- Attempt 4: wait 2s

**Timeout behavior:**
- `HTTP_TIMEOUT` (10s): Maximum time for a single HTTP request
- `SCRAPE_TIMEOUT` (30s): Hard cap on total time for all retries combined

> **Note:** When configuring Prometheus/VictoriaMetrics, set the scrape timeout to be at least equal to or greater than `SCRAPE_TIMEOUT` (recommend 60s).

### CouchDB Authentication

Authentication credentials can be included directly in the `COUCHDB_URL` using standard URL format:

```
http://username:password@hostname:5984
```

**Examples:**

```bash
# With authentication
export COUCHDB_URL="http://admin:secretpassword@localhost:5984"

# Without authentication (local development only)
export COUCHDB_URL="http://localhost:5984"
```

> **Security Note:** Credentials in the URL are automatically redacted in log output (password replaced with `***`).

## Metrics

All metrics are prefixed with `couchdb_` and include the following common labels:
- `node_name`: CouchDB node name (e.g., `couchdb@dev-id-couchdb-0.dev-id-couchdb.couchdb-dev-id.svc.cluster.local`)
- `pod_name`: Kubernetes pod name
- `namespace`: Kubernetes namespace
- `cluster_name`: Cluster identifier

### System Metrics (Gauges)

| Metric | Description |
|--------|-------------|
| `couchdb_uptime_seconds` | CouchDB node uptime in seconds |
| `couchdb_memory_bytes{type="..."}` | Memory usage by type (other, atom, atom_used, processes, processes_used, binary, code, ets) |
| `couchdb_run_queue` | Erlang VM run queue length |
| `couchdb_run_queue_dirty_cpu` | Erlang VM dirty CPU run queue length |
| `couchdb_ets_table_count` | Number of ETS tables |
| `couchdb_os_proc_count` | Number of OS processes spawned by CouchDB |
| `couchdb_stale_proc_count` | Number of stale OS processes |
| `couchdb_process_count` | Number of Erlang processes |
| `couchdb_process_limit` | Maximum number of Erlang processes allowed |
| `couchdb_internal_replication_jobs` | Number of internal replication jobs |

### System Metrics (Counters)

| Metric | Description |
|--------|-------------|
| `couchdb_context_switches_total` | Total number of context switches |
| `couchdb_reductions_total` | Total number of reductions |
| `couchdb_gc_count_total` | Total number of garbage collections |
| `couchdb_gc_words_reclaimed_total` | Total words reclaimed by garbage collection |
| `couchdb_io_bytes_total{direction="input\|output"}` | Total I/O bytes by direction |

### Message Queue Metrics (Gauges)

For simple message queues (integer value):

| Metric | Description |
|--------|-------------|
| `couchdb_message_queue_size{queue="..."}` | Size of the message queue |

For detailed message queues (with statistics):

| Metric | Description |
|--------|-------------|
| `couchdb_message_queue_count{queue="..."}` | Count of messages in queue |
| `couchdb_message_queue_min{queue="..."}` | Minimum queue length |
| `couchdb_message_queue_max{queue="..."}` | Maximum queue length |
| `couchdb_message_queue_p50{queue="..."}` | 50th percentile of queue length |
| `couchdb_message_queue_p90{queue="..."}` | 90th percentile of queue length |
| `couchdb_message_queue_p99{queue="..."}` | 99th percentile of queue length |

### Active Compaction Metrics (Gauges)

The exporter reads `/_active_tasks` and emits per-task metrics for active `database_compaction` and `view_compaction` tasks only. `/_active_tasks` can return cluster-wide tasks, so each sidecar filters tasks to its own discovered `node_name` to avoid duplicate series.

Active compaction metrics include the common labels plus:
- `task_type`: `database_compaction` or `view_compaction`
- `database_hash`: first 16 hex characters of the SHA-256 hash of the CouchDB database path
- `design_document`: design document name for view compactions, or `none`
- `pid`: CouchDB task process id

The raw database path is intentionally not exported as a label to reduce cardinality and avoid exposing database names.

| Metric | Description |
|--------|-------------|
| `couchdb_active_compaction_task` | Active compaction task marker; value is `1` while the task is present |
| `couchdb_active_compaction_progress_percent` | Compaction progress percentage reported by CouchDB |
| `couchdb_active_compaction_changes_done` | Number of changes processed by the compaction task |
| `couchdb_active_compaction_total_changes` | Total changes expected for the compaction task |
| `couchdb_active_compaction_remaining_changes` | `total_changes - changes_done`, clamped at zero |
| `couchdb_active_compaction_age_seconds` | Seconds since `started_on` |
| `couchdb_active_compaction_update_age_seconds` | Seconds since `updated_on`; useful for stuck-progress alerts |
| `couchdb_active_compaction_changes_per_second` | Average changes processed per second since task start |
| `couchdb_active_compaction_estimated_remaining_seconds` | Estimated remaining seconds based on average changes per second |

### Exporter Metrics

| Metric | Description |
|--------|-------------|
| `couchdb_exporter_scrape_successful` | Whether the last scrape was successful (1 = success, 0 = failure) |
| `couchdb_active_tasks_scrape_successful` | Whether the last `/_active_tasks` scrape was successful (1 = success, 0 = failure) |

## HTTP Endpoints

| Endpoint | Description |
|----------|-------------|
| `/metrics` | Prometheus metrics endpoint |
| `/health` | Liveness probe (always returns 200 OK) |
| `/ready` | Readiness probe (returns 200 OK if connected to CouchDB) |

## Building

### Local Build

```bash
# Build binary (native architecture)
make build

# Build for specific architectures
make build-linux-amd64    # Linux x86-64
make build-linux-arm64    # Linux ARM64
make build-linux-all      # Both architectures

# Run tests
make test

# Run locally
export COUCHDB_URL="http://admin:password@localhost:5984"
export HOSTNAME=my-couchdb-node
make run
```

### Docker Build

```bash
# Build Docker image (single architecture, for local development)
make docker-build

# Build multi-architecture Docker image (requires docker buildx)
# First, create a buildx builder if you haven't:
docker buildx create --name multiarch --use

# Build for both amd64 and arm64
make docker-buildx

# Build and push multi-arch image to registry
make docker-buildx-push

# Run tests in Docker
make docker-test

# Run container locally
make docker-run
```

## Deployment

### Kubernetes Secret for CouchDB Credentials

Store CouchDB credentials securely using a Kubernetes Secret:

```yaml
apiVersion: v1
kind: Secret
metadata:
  name: couchdb-metrics-exporter
  namespace: your-namespace
type: Opaque
stringData:
  couchdb-url: "http://admin:your-secret-password@localhost:5984"
```

### Kubernetes Sidecar

Add the exporter as a sidecar container to your CouchDB pod:

```yaml
spec:
  containers:
    - name: couchdb
      image: couchdb:3.3
      ports:
        - containerPort: 5984
          name: couchdb
      # ... other CouchDB config

    - name: metrics-exporter
      image: your-registry/couchdb-system-metrics-exporter:latest
      ports:
        - containerPort: 9984
          name: metrics
      env:
        - name: COUCHDB_URL
          valueFrom:
            secretKeyRef:
              name: couchdb-metrics-exporter
              key: couchdb-url
        - name: HOSTNAME
          valueFrom:
            fieldRef:
              fieldPath: metadata.name
        - name: POD_NAME
          valueFrom:
            fieldRef:
              fieldPath: metadata.name
        - name: NAMESPACE
          valueFrom:
            fieldRef:
              fieldPath: metadata.namespace
        - name: CLUSTER_NAME
          value: "my-cluster"
      livenessProbe:
        httpGet:
          path: /health
          port: metrics
        initialDelaySeconds: 5
        periodSeconds: 10
      readinessProbe:
        httpGet:
          path: /ready
          port: metrics
        initialDelaySeconds: 5
        periodSeconds: 10
      resources:
        requests:
          cpu: 10m
          memory: 32Mi
        limits:
          cpu: 100m
          memory: 64Mi
```

### Service Configuration

Ensure your Service exposes the metrics port:

```yaml
apiVersion: v1
kind: Service
metadata:
  name: couchdb
spec:
  ports:
    - name: couchdb
      port: 5984
      targetPort: 5984
    - name: metrics
      port: 9984
      targetPort: 9984
  selector:
    app: couchdb
```

### ServiceMonitor (for Prometheus Operator / VictoriaMetrics)

```yaml
apiVersion: monitoring.coreos.com/v1
kind: ServiceMonitor
metadata:
  name: couchdb-system-metrics
spec:
  selector:
    matchLabels:
      app: couchdb
  endpoints:
    - port: metrics
      path: /metrics
      interval: 15s
  namespaceSelector:
    matchNames:
      - your-namespace
```

## Node Name Discovery

The exporter automatically discovers the CouchDB node name by:

1. Reading the `HOSTNAME` environment variable (e.g., `dev-id-couchdb-0`)
2. Fetching `/_membership` from CouchDB to get the list of all nodes
3. Finding the node name that contains the hostname (e.g., `couchdb@dev-id-couchdb-0.dev-id-couchdb.couchdb-dev-id.svc.cluster.local`)
4. Using the discovered node name for all subsequent `/_node/{node}/_system` requests

This ensures metrics are correctly attributed to the specific CouchDB node.

## Development

### Prerequisites

- Go 1.23.9+
- Docker (for container builds)
- Make

### Project Structure

```
.
├── main.go                      # Application entry point
├── client/
│   └── couchdb_client.go        # CouchDB HTTP client
├── collector/
│   └── system_collector.go      # Prometheus collector
├── types/
│   └── system_metrics.go        # JSON type definitions
├── Dockerfile                   # Multi-stage Docker build
├── Makefile                     # Build automation
└── README.md                    # This file
```

### Make Targets

```bash
make help          # Show all available targets
make build         # Build binary
make test          # Run tests
make docker-build  # Build Docker image
make docker-test   # Run tests in Docker
make fmt           # Format code
make vet           # Vet code
make lint          # Lint code (requires golangci-lint)
```

## License

MIT License
