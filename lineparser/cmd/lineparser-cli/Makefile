.PHONY: all build build-windows build-linux clean run help

APP_NAME     := lineparser-cli
CMD_DIR      := .
OUTPUT_DIR   := ./bin

# 版本信息（可从 git tag 或环境变量读取）
VERSION      ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
BUILD_TIME   := $(shell date "+%Y-%m-%dT%H:%M:%S")
LDFLAGS      := -ldflags "-s -w -X main.version=$(VERSION) -X main.buildTime=$(BUILD_TIME)"

# 不携带参数时默认编译当前平台
build-local: $(OUTPUT_DIR)
	go build $(LDFLAGS) -o $(OUTPUT_DIR)/$(APP_NAME) $(CMD_DIR)

# 携带参数 all 时编译所有平台
all: $(OUTPUT_DIR) build-windows build-linux

$(OUTPUT_DIR):
	mkdir -p $@

build-windows: $(OUTPUT_DIR)
	GOOS=windows GOARCH=amd64 go build $(LDFLAGS) -o $(OUTPUT_DIR)/$(APP_NAME)-windows-amd64.exe $(CMD_DIR)

build-linux: $(OUTPUT_DIR)
	GOOS=linux GOARCH=amd64 go build $(LDFLAGS) -o $(OUTPUT_DIR)/$(APP_NAME)-linux-amd64 $(CMD_DIR)

clean:
	rm -rf $(OUTPUT_DIR)

run:
	go run $(CMD_DIR)

help:
	@echo "用法: make [target]"
	@echo ""
	@echo "目标:"
	@echo "  build-local       编译当前平台（默认，直接执行 make）"
	@echo "  all               交叉编译所有平台 (Windows + Linux)"
	@echo "  build-windows      编译 Windows amd64"
	@echo "  build-linux        编译 Linux amd64"
	@echo "  clean             清理输出目录"
	@echo "  run               直接运行（go run）"
	@echo ""
	@echo "变量:"
	@echo "  VERSION=1.0.0    指定版本号（默认从 git 获取）"
