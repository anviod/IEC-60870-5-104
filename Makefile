# edgeCore IEC 60870-5-104 driver build targets.
# CGO is disabled so the driver and simulators stay static on edge devices.
CGO_ENABLED ?= 0
CMDS := ./cmd/master-simulator ./cmd/slave-simulator ./cmd/slave-special

.PHONY: all vet test-short test test-race bench stress test-all fmt build build-smoke clean cross \
	cross-armv7 cross-arm64 cross-linux-amd64 cross-windows-amd64 \
	cross-darwin-amd64 cross-darwin-arm64

all: vet test-short test-race build-smoke

vet:
	go vet ./...

test-short:
	CGO_ENABLED=$(CGO_ENABLED) go test -short ./...

test:
	CGO_ENABLED=$(CGO_ENABLED) go test ./...

test-race:
	CGO_ENABLED=$(CGO_ENABLED) go test -race -count=1 -timeout 120s ./...

bench:
	CGO_ENABLED=$(CGO_ENABLED) go test -bench=. -benchmem -benchtime=1s -run=^$ ./internal/driver/ice104/...

stress:
	CGO_ENABLED=$(CGO_ENABLED) go test -race -count=1 -timeout 300s -run "TestStress|TestRace" ./...

test-all: test-race bench stress

build:
	CGO_ENABLED=$(CGO_ENABLED) go build ./...
	CGO_ENABLED=$(CGO_ENABLED) go build $(CMDS)

build-smoke:
	CGO_ENABLED=$(CGO_ENABLED) go build ./internal/driver/...

fmt:
	gofmt -w .

clean:
	rm -f bin/*

cross-armv7:
	CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 go build ./...
	CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 go build -o bin/master-simulator-linux-armv7 ./cmd/master-simulator

cross-arm64:
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build ./...
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o bin/master-simulator-linux-arm64 ./cmd/master-simulator

cross-linux-amd64:
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build ./...
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o bin/master-simulator-linux-amd64 ./cmd/master-simulator

cross-windows-amd64:
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build ./...
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -o bin/master-simulator-windows-amd64.exe ./cmd/master-simulator

cross-darwin-amd64:
	CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 go build ./...
	CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 go build -o bin/master-simulator-darwin-amd64 ./cmd/master-simulator

cross-darwin-arm64:
	CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build ./...
	CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -o bin/master-simulator-darwin-arm64 ./cmd/master-simulator

cross: cross-armv7 cross-arm64 cross-linux-amd64 cross-windows-amd64 cross-darwin-amd64 cross-darwin-arm64
