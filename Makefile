VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
BINARY = runwatch
LDFLAGS = -s -w -X main.Version=$(VERSION)

.PHONY: build test clean release-dry

build:
	CGO_ENABLED=0 go build -ldflags "$(LDFLAGS)" -o $(BINARY) .

build-linux:
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o $(BINARY)-linux-amd64 .
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -ldflags "$(LDFLAGS)" -o $(BINARY)-linux-arm64 .

test:
	go test -v ./...

clean:
	rm -f $(BINARY) $(BINARY)-linux-amd64 $(BINARY)-linux-arm64

release-dry:
	goreleaser release --snapshot --clean
