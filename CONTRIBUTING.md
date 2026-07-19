# Contributing to TurnScope

Thanks for helping improve TurnScope.

## Development

TurnScope requires Go 1.26 or newer.

```bash
git clone https://github.com/tageecc/turnscope.git
cd turnscope
go mod download
make test
make build
```

Run it against the default local Codex home:

```bash
./turnscope --latest
```

## Before opening a pull request

```bash
gofmt -w .
go vet ./...
go test -race ./...
go build ./cmd/turnscope
```

Keep changes focused. Include tests for parser, timing, or layout behavior when
the change affects those areas. Screenshots and rollout excerpts in issues must
use synthetic data.
