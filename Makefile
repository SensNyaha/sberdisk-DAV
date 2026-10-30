.PHONY: build test vet fmt
build:
	mkdir -p bin
	go build -trimpath -o bin/sberdisk ./cmd/sberdisk

test:
	go test ./...

vet:
	go vet ./...

fmt:
	gofmt -w cmd pkg internal
