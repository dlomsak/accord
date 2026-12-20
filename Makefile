BIN ?= bin/accord
INSTALL_DIR ?= $(HOME)/.local/bin

.PHONY: build install test check demo fmt clean

build:
	@mkdir -p $(dir $(BIN))
	go build -o $(BIN) ./cmd/accord

install: build
	@mkdir -p $(INSTALL_DIR)
	cp $(BIN) $(INSTALL_DIR)/accord
	@echo "Installed accord to $(INSTALL_DIR)/accord"

test:
	go test ./...

check: build
	./$(BIN) check --all --strict

demo: build
	./examples/conflict-demo/run.sh $(CURDIR)/$(BIN)

fmt:
	gofmt -w cmd internal

clean:
	rm -rf bin
