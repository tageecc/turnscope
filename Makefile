.PHONY: build install test race vet fmt run clean

build:
	go build -trimpath -o turnscope ./cmd/turnscope

install:
	go install ./cmd/turnscope

test:
	go test ./...

race:
	go test -race ./...

vet:
	go vet ./...

fmt:
	gofmt -w .

run: build
	./turnscope

clean:
	rm -f turnscope coverage.out
