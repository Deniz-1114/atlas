APP_NAME := atlas
MODULE := github.com/Deniz-1114/atlas
PROJECT_DIR := $(shell pwd)
BIN_DIR := $(PROJECT_DIR)/bin
HOST_BIN := $(BIN_DIR)/$(APP_NAME)
LINUX_BIN := $(BIN_DIR)/$(APP_NAME)-linux

.PHONY: build run test vet lint tidy clean deps

build: tidy
	@mkdir -p $(BIN_DIR)
	cd $(PROJECT_DIR) && go build -o $(HOST_BIN) ./cmd/atlas
	@echo "Build complete: $(HOST_BIN)"

build-linux: tidy
	@mkdir -p $(BIN_DIR)
	cd $(PROJECT_DIR) && GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o $(LINUX_BIN) ./cmd/atlas
	@echo "Build complete: $(LINUX_BIN)"

run: build
	ATLAS_DATA_DIR=/tmp/atlas-data PORT=8085 $(HOST_BIN) -host 0.0.0.0 -port 8085

test:
	cd $(PROJECT_DIR) && go test ./...

vet:
	cd $(PROJECT_DIR) && go vet ./...

lint: vet
	cd $(PROJECT_DIR) && gofmt -l . | grep -v '^$$' || true

tidy:
	cd $(PROJECT_DIR) && go mod tidy

deps:
	cd $(PROJECT_DIR) && go mod download

clean:
	rm -rf $(BIN_DIR)
