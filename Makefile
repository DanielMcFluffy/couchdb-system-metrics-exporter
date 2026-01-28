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

# Build for Linux (useful for cross-compilation on macOS)
.PHONY: build-linux
build-linux:
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 $(GO) build $(GOFLAGS) -o bin/$(BINARY_NAME)-linux-amd64 .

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

# Build Docker image
.PHONY: docker-build
docker-build:
	docker build -t $(IMAGE_NAME):$(IMAGE_TAG) .

# Build Docker image with specific tag
.PHONY: docker-build-tag
docker-build-tag:
	docker build -t $(IMAGE_NAME):$(TAG) .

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
	@echo "  build          - Build the binary"
	@echo "  build-linux    - Build for Linux (cross-compile)"
	@echo "  test           - Run tests"
	@echo "  test-coverage  - Run tests with coverage report"
	@echo "  run            - Run the application locally"
	@echo "  clean          - Clean build artifacts"
	@echo "  deps           - Download dependencies"
	@echo "  tidy           - Tidy dependencies"
	@echo "  fmt            - Format code"
	@echo "  lint           - Lint code (requires golangci-lint)"
	@echo "  vet            - Vet code"
	@echo "  docker-build   - Build Docker image"
	@echo "  docker-test    - Run tests in Docker"
	@echo "  docker-push    - Push Docker image"
	@echo "  docker-run     - Run Docker container locally"
	@echo "  help           - Show this help"
