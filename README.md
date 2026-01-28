# CouchDB System Metrics Exporter

A Prometheus exporter for CouchDB `/_node/{node}/_system` metrics. Designed to run as a sidecar container alongside CouchDB pods in Kubernetes.

## Overview

This exporter:
- Scrapes CouchDB's `/_node/{node}/_system` endpoint
- Converts JSON metrics to Prometheus format
- Auto-discovers the CouchDB node name via `/_membership` endpoint
- Exposes metrics on `/metrics` endpoint for Prometheus/VictoriaMetrics to scrape
- Adds common labels for pod identification in Kubernetes

## Features

- **Auto Node Discovery**: Automatically discovers the CouchDB node name by matching the `HOSTNAME` environment variable against the `/_membership` response
- **Kubernetes Native**: Designed for sidecar deployment with proper labels for multi-pod identification
- **Health Checks**: Provides `/health` and `/ready` endpoints for Kubernetes probes
- **Lightweight**: Small binary size with minimal dependencies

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
| `HTTP_TIMEOUT` | HTTP client timeout | `10s` |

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

### Exporter Metrics

| Metric | Description |
|--------|-------------|
| `couchdb_exporter_scrape_successful` | Whether the last scrape was successful (1 = success, 0 = failure) |

## HTTP Endpoints

| Endpoint | Description |
|----------|-------------|
| `/metrics` | Prometheus metrics endpoint |
| `/health` | Liveness probe (always returns 200 OK) |
| `/ready` | Readiness probe (returns 200 OK if connected to CouchDB) |

## Building

### Local Build

```bash
# Build binary
make build

# Run tests
make test

# Run locally
export COUCHDB_URL="http://admin:password@localhost:5984"
export HOSTNAME=my-couchdb-node
make run
```

### Docker Build

```bash
# Build Docker image
make docker-build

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
