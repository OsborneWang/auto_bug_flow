# BugFlow Makefile
export PATH := /usr/local/go/bin:$(PATH)

BIN := bin/bugflow
VERSION ?= 1.0.0
LDFLAGS := -s -w

.PHONY: all deps web build runtime-image run test test-web vet check pi-smoke clean

all: build

deps:
	go mod download
	cd web && pnpm install

web:
	cd web && pnpm install --frozen-lockfile && pnpm build

build: web
	go build -trimpath -ldflags "$(LDFLAGS)" -o $(BIN) ./cmd/bugflow
	@echo "Built $(BIN)"

runtime-image:
	mkdir -p deploy/container
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o deploy/container/bugflow-webproxy ./cmd/webproxy
	docker build -t bugflow/runtime:local deploy/container

run: build
	./$(BIN) -config config.yaml

test:
	go test ./...

test-web:
	cd web && pnpm typecheck

vet:
	go vet ./...

check: vet test test-web

pi-smoke:
	BUGFLOW_REAL_PI_SMOKE=1 go test ./internal/agent -run TestRealPiSmoke -v

clean:
	rm -rf bin web/dist
