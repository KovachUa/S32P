.PHONY: build-x86 build-arm docker-x86 docker-arm clean

APP_NAME=s32p
BUILD_DIR=bin

all: build-x86 build-arm

# 1. Локальна крос-компіляція (якщо встановлено Go)
build-x86:
	@echo "Building locally for x86_64 (amd64)..."
	GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o $(BUILD_DIR)/$(APP_NAME)-linux-amd64 ./cmd/s32p

build-arm:
	@echo "Building locally for ARM64..."
	GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -o $(BUILD_DIR)/$(APP_NAME)-linux-arm64 ./cmd/s32p

# 2. Крос-компіляція через Docker (не вимагає локального Go, витягує бінарник на хост)
docker-x86:
	@echo "Compiling for x86_64 (amd64) via Docker..."
	mkdir -p $(BUILD_DIR)
	docker build --build-arg TARGETARCH=amd64 --target builder -t $(APP_NAME)-builder-amd64 .
	docker create --name extract-x86 $(APP_NAME)-builder-amd64
	docker cp extract-x86:/bin/s32p $(BUILD_DIR)/$(APP_NAME)-linux-amd64
	docker rm -v extract-x86

docker-arm:
	@echo "Compiling for ARM64 via Docker..."
	mkdir -p $(BUILD_DIR)
	docker build --build-arg TARGETARCH=arm64 --target builder -t $(APP_NAME)-builder-arm64 .
	docker create --name extract-arm $(APP_NAME)-builder-arm64
	docker cp extract-arm:/bin/s32p $(BUILD_DIR)/$(APP_NAME)-linux-arm64
	docker rm -v extract-arm

clean:
	@echo "Cleaning up..."
	rm -rf $(BUILD_DIR)
