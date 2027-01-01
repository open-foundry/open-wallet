.PHONY: deps build run test fmt mcp integration

deps:
	cd apps/web && npm ci
	go mod download

build:
	cd apps/web && npm run build
	go build ./...

run: build
	go run ./cmd/server

test:
	go test ./...

integration:
	TEST_DATABASE_URL="$${DATABASE_URL:?Run make integration in the dev container}" go test -count=1 ./internal/wallet ./cmd/mcp

fmt:
	gofmt -w cmd integrations internal migrations apps/web/embed.go

mcp:
	go build -o bin/openwallet-mcp ./cmd/mcp
