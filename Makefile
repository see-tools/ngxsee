BIN_DIR ?= /usr/local/bin
LDFLAGS  = -X main.version=$$(git describe --tags --always 2>/dev/null || echo dev)

.PHONY: build install test cover check integration tidy

build:
	go build -ldflags "$(LDFLAGS)" -o ngxsee .

# Install on this machine: afterwards just run `ngxsee`
install: build
	sudo install -m 755 ngxsee $(BIN_DIR)/ngxsee

test:
	go test -race ./...

cover:
	go test -race -coverprofile=cover.out ./... && go tool cover -func=cover.out | tail -1

# What CI runs: formatting, vet, tests
check:
	@test -z "$$(gofmt -l .)" || { echo "gofmt needed on:"; gofmt -l .; exit 1; }
	go vet ./...
	go test ./...

# Enable, disable and refuse a broken site with a real nginx -t (needs nginx;
# CI runs it as root)
integration:
	go test -c -tags integration -o /tmp/ngxsee-manage.test ./internal/manage
	sudo /tmp/ngxsee-manage.test -test.run Integration -test.v

# Update go.mod/go.sum on purpose, not as a side effect of every build
tidy:
	go mod tidy
