.PHONY: all build test clean docker-build docker-push run-local help

# Variables
DOCKER_REGISTRY ?= ghcr.io/owen-richards
VERSION ?= latest

# Go build settings
GO := go
GOFLAGS := -v
LDFLAGS := -s -w

# Binaries
BINARIES := log-collector metrics-collector trace-collector query-api

all: build

## Build all binaries
build: build-collectors build-api

build-collectors:
	$(GO) build $(GOFLAGS) -ldflags "$(LDFLAGS)" -o bin/log-collector ./collector/logs
	$(GO) build $(GOFLAGS) -ldflags "$(LDFLAGS)" -o bin/metrics-collector ./collector/metrics
	$(GO) build $(GOFLAGS) -ldflags "$(LDFLAGS)" -o bin/trace-collector ./collector/traces

build-api:
	$(GO) build $(GOFLAGS) -ldflags "$(LDFLAGS)" -o bin/query-api ./api/query

## Run tests
test:
	$(GO) test -v -race -cover ./...

## Run tests with coverage
test-coverage:
	$(GO) test -v -race -coverprofile=coverage.out ./...
	$(GO) tool cover -html=coverage.out -o coverage.html

## Clean build artifacts
clean:
	rm -rf bin/
	rm -f coverage.out coverage.html

## Format code
fmt:
	$(GO) fmt ./...
	cd dashboard/web && npm run format || true

## Lint code
lint:
	golangci-lint run ./...
	cd dashboard/web && npm run lint || true

## Download dependencies
deps:
	$(GO) mod download
	$(GO) mod tidy
	cd dashboard/web && npm install

## Build Docker images
docker-build:
	docker build -f deployments/docker/Dockerfile.collector --build-arg COLLECTOR_TYPE=logs -t $(DOCKER_REGISTRY)/observability-platform/log-collector:$(VERSION) .
	docker build -f deployments/docker/Dockerfile.collector --build-arg COLLECTOR_TYPE=metrics -t $(DOCKER_REGISTRY)/observability-platform/metrics-collector:$(VERSION) .
	docker build -f deployments/docker/Dockerfile.collector --build-arg COLLECTOR_TYPE=traces -t $(DOCKER_REGISTRY)/observability-platform/trace-collector:$(VERSION) .
	docker build -f deployments/docker/Dockerfile.api -t $(DOCKER_REGISTRY)/observability-platform/query-api:$(VERSION) .
	docker build -f deployments/docker/Dockerfile.dashboard -t $(DOCKER_REGISTRY)/observability-platform/dashboard:$(VERSION) .

## Push Docker images
docker-push:
	docker push $(DOCKER_REGISTRY)/observability-platform/log-collector:$(VERSION)
	docker push $(DOCKER_REGISTRY)/observability-platform/metrics-collector:$(VERSION)
	docker push $(DOCKER_REGISTRY)/observability-platform/trace-collector:$(VERSION)
	docker push $(DOCKER_REGISTRY)/observability-platform/query-api:$(VERSION)
	docker push $(DOCKER_REGISTRY)/observability-platform/dashboard:$(VERSION)

## Run local development environment
run-local:
	docker-compose -f deployments/docker/docker-compose.yml up -d

## Stop local development environment
stop-local:
	docker-compose -f deployments/docker/docker-compose.yml down

## View local logs
logs:
	docker-compose -f deployments/docker/docker-compose.yml logs -f

## Run log collector locally
run-log-collector:
	CLICKHOUSE_ADDR=localhost:9000 $(GO) run ./collector/logs

## Run metrics collector locally
run-metrics-collector:
	CLICKHOUSE_ADDR=localhost:9000 $(GO) run ./collector/metrics

## Run trace collector locally
run-trace-collector:
	CLICKHOUSE_ADDR=localhost:9000 $(GO) run ./collector/traces

## Run query API locally
run-api:
	CLICKHOUSE_ADDR=localhost:9000 $(GO) run ./api/query

## Run dashboard locally
run-dashboard:
	cd dashboard/web && npm start

## Deploy to Kubernetes
k8s-deploy:
	kubectl apply -f deployments/kubernetes/namespace.yaml
	kubectl apply -f deployments/kubernetes/clickhouse.yaml
	kubectl apply -f deployments/kubernetes/collectors.yaml
	kubectl apply -f deployments/kubernetes/api-dashboard.yaml

## Delete Kubernetes deployment
k8s-delete:
	kubectl delete -f deployments/kubernetes/api-dashboard.yaml || true
	kubectl delete -f deployments/kubernetes/collectors.yaml || true
	kubectl delete -f deployments/kubernetes/clickhouse.yaml || true
	kubectl delete -f deployments/kubernetes/namespace.yaml || true

## Initialize ClickHouse schema
init-schema:
	cat storage/clickhouse/schema.sql | docker exec -i observability-clickhouse clickhouse-client

## Generate sample data
generate-sample-data:
	@echo "Generating sample logs..."
	@for i in $$(seq 1 100); do \
		curl -s -X POST http://localhost:8081/v1/logs \
			-H "Content-Type: application/json" \
			-d "{\"logs\":[{\"level\":\"info\",\"message\":\"Sample log message $$i\",\"service\":\"sample-service\"}]}"; \
	done
	@echo "\nGenerating sample metrics..."
	@for i in $$(seq 1 100); do \
		curl -s -X POST http://localhost:8082/v1/metrics \
			-H "Content-Type: application/json" \
			-d "{\"metrics\":[{\"name\":\"sample_counter\",\"value\":$$i,\"type\":\"counter\"}]}"; \
	done
	@echo "\nDone!"

## Show help
help:
	@echo "Available targets:"
	@echo ""
	@echo "  build              - Build all binaries"
	@echo "  test               - Run tests"
	@echo "  test-coverage      - Run tests with coverage report"
	@echo "  clean              - Clean build artifacts"
	@echo "  fmt                - Format code"
	@echo "  lint               - Lint code"
	@echo "  deps               - Download dependencies"
	@echo ""
	@echo "  docker-build       - Build Docker images"
	@echo "  docker-push        - Push Docker images"
	@echo ""
	@echo "  run-local          - Start local Docker Compose environment"
	@echo "  stop-local         - Stop local Docker Compose environment"
	@echo "  logs               - View Docker Compose logs"
	@echo ""
	@echo "  run-log-collector  - Run log collector locally"
	@echo "  run-metrics-collector - Run metrics collector locally"
	@echo "  run-trace-collector - Run trace collector locally"
	@echo "  run-api            - Run query API locally"
	@echo "  run-dashboard      - Run dashboard locally"
	@echo ""
	@echo "  k8s-deploy         - Deploy to Kubernetes"
	@echo "  k8s-delete         - Delete Kubernetes deployment"
	@echo ""
	@echo "  init-schema        - Initialize ClickHouse schema"
	@echo "  generate-sample-data - Generate sample data"
