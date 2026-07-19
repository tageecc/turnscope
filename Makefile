.PHONY: build install test race vet fmt run npm-test npm-packages clean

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

npm-test:
	npm --prefix npm test

npm-packages:
	node npm/scripts/build-binaries.mjs --version 0.0.0-dev.0 --output .dist/npm-binaries
	node npm/scripts/build-packages.mjs --version 0.0.0-dev.0 --artifacts .dist/npm-binaries --output .dist/npm-packages
	node npm/scripts/verify-packages.mjs --root .dist/npm-packages
	node npm/scripts/smoke-install.mjs --root .dist/npm-packages

clean:
	rm -rf turnscope coverage.out .dist
