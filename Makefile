.PHONY: build test vet fmt
build:
	mkdir -p bin
	go build -trimpath -o bin/sberdisk ./cmd/sberdisk

ROOT_PACKAGES := ./cmd/... ./internal/... ./pkg/...

test:
	go test $(ROOT_PACKAGES)

vet:
	go vet $(ROOT_PACKAGES)

fmt:
	gofmt -w cmd pkg internal
