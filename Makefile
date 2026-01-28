# CouchDB System Metrics Exporter - Makefile

# Variables
BINARY_NAME=couchdb-system-metrics-exporter
IMAGE_NAME=couchdb-system-metrics-exporter
IMAGE_TAG=latest
GO=go
GOFLAGS=-ldflags="-w -s"

# Default target
.PHONY: all
all: build

# Build the binary
.PHONY: build
build:
	CGO_ENABLED=0 $(GO) build $(GOFLAGS) -o bin/$(BINARY_NAME) .

# Build for Linux AMD64
.PHONY: build-linux-amd64
build-linux-amd64:
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 $(GO) build $(GOFLAGS) -o bin/$(BINARY_NAME)-linux-amd64 .

# Build for Linux ARM64
.PHONY: build-linux-arm64
build-linux-arm64:
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 $(GO) build $(GOFLAGS) -o bin/$(BINARY_NAME)-linux-arm64 .

# Build for all supported Linux architectures
.PHONY: build-linux-all
build-linux-all: build-linux-amd64 build-linux-arm64

# Run tests
.PHONY: test
test:
	$(GO) test -v ./...

# Run tests with coverage
.PHONY: test-coverage
test-coverage:
	$(GO) test -v -coverprofile=coverage.out ./...
	$(GO) tool cover -html=coverage.out -o coverage.html

# Run the application locally
.PHONY: run
run:
	$(GO) run .

# Clean build artifacts
.PHONY: clean
clean:
	rm -rf bin/
	rm -f coverage.out coverage.html

# Download dependencies
.PHONY: deps
deps:
	$(GO) mod download
	$(GO) mod verify

# Tidy dependencies
.PHONY: tidy
tidy:
	$(GO) mod tidy

# Format code
.PHONY: fmt
fmt:
	$(GO) fmt ./...

# Lint code (requires golangci-lint)
.PHONY: lint
lint:
	golangci-lint run

# Vet code
.PHONY: vet
vet:
	$(GO) vet ./...

# Build Docker image (single architecture, for local development)
.PHONY: docker-build
docker-build:
	docker build -t $(IMAGE_NAME):$(IMAGE_TAG) .

# Build Docker image with specific tag
.PHONY: docker-build-tag
docker-build-tag:
	docker build -t $(IMAGE_NAME):$(TAG) .

# Build multi-arch Docker image using buildx (requires: docker buildx create --use)
# Use --push to push directly to registry, or --load for single-arch local load
.PHONY: docker-buildx
docker-buildx:
	docker buildx build --platform linux/amd64,linux/arm64 -t $(IMAGE_NAME):$(IMAGE_TAG) .

# Build and push multi-arch Docker image to registry
.PHONY: docker-buildx-push
docker-buildx-push:
	docker buildx build --platform linux/amd64,linux/arm64 -t $(IMAGE_NAME):$(IMAGE_TAG) --push .

# Run Docker tests
.PHONY: docker-test
docker-test:
	docker build --target=test .

# Push Docker image (requires docker login)
.PHONY: docker-push
docker-push:
	docker push $(IMAGE_NAME):$(IMAGE_TAG)

# Run Docker container locally
.PHONY: docker-run
docker-run:
	docker run -it --rm \
		-p 9984:9984 \
		-e COUCHDB_URL=http://host.docker.internal:5984 \
		-e HOSTNAME=local-test \
		-e NAMESPACE=default \
		-e CLUSTER_NAME=local \
		$(IMAGE_NAME):$(IMAGE_TAG)

# Show help
.PHONY: help
help:
	@echo "Available targets:"
	@echo "  build              - Build the binary (native architecture)"
	@echo "  build-linux-amd64  - Build for Linux AMD64"
	@echo "  build-linux-arm64  - Build for Linux ARM64"
	@echo "  build-linux-all    - Build for all Linux architectures"
	@echo "  test               - Run tests"
	@echo "  test-coverage      - Run tests with coverage report"
	@echo "  run                - Run the application locally"
	@echo "  clean              - Clean build artifacts"
	@echo "  deps               - Download dependencies"
	@echo "  tidy               - Tidy dependencies"
	@echo "  fmt                - Format code"
	@echo "  lint               - Lint code (requires golangci-lint)"
	@echo "  vet                - Vet code"
	@echo "  docker-build       - Build Docker image (single arch)"
	@echo "  docker-buildx      - Build multi-arch Docker image (amd64, arm64)"
	@echo "  docker-buildx-push - Build and push multi-arch Docker image"
	@echo "  docker-test        - Run tests in Docker"
	@echo "  docker-push        - Push Docker image"
	@echo "  docker-run         - Run Docker container locally"
	@echo "  help               - Show this help"
