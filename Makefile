APP := go-cds
CMD := ./cmd/go-cds
BIN_DIR := ./bin
BIN := $(BIN_DIR)/$(APP)
CONFIG ?= ./example.download.toml
PREFIX ?= /usr/local/bin

.PHONY: build
build:
	mkdir -p $(BIN_DIR)
	go build -o $(BIN) $(CMD)

.PHONY: install
install:
	go build -o $(PREFIX)/$(APP) $(CMD)

.PHONY: run
run:
	go run $(CMD) -config $(CONFIG)

.PHONY: test
test:
	go test ./...

.PHONY: fmt
fmt:
	gofmt -w *.go cmd/go-cds/*.go

.PHONY: check
check: fmt test build

.PHONY: demo-resume
demo-resume:
	go run ./examples/resume-demo

.PHONY: clean
clean:
	rm -rf $(BIN)
