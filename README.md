# TurnScope

[![CI](https://github.com/tageecc/turnscope/actions/workflows/ci.yml/badge.svg)](https://github.com/tageecc/turnscope/actions/workflows/ci.yml) [![MIT License](https://img.shields.io/badge/license-MIT-5EEAD4.svg)](LICENSE) · [简体中文](README.zh-CN.md)

Codex can spend minutes on a turn while the UI only says it is still working. That leaves a fairly basic question unanswered: was the time spent on the model, a shell command, an MCP call, or output streaming?

I built TurnScope to answer that from the session data Codex already keeps on disk. It is a read-only terminal app. There is no daemon, browser UI, account, or telemetry upload.

![TurnScope timeline and event inspector](docs/turnscope-preview.svg)

## Install

TurnScope needs Go 1.26 or newer and at least one local Codex session.

```bash
go install github.com/tageecc/turnscope/cmd/turnscope@latest
turnscope --latest
```

To build the current source instead:

```bash
git clone https://github.com/tageecc/turnscope.git
cd turnscope
make build
./turnscope --latest
```

## What it shows

- The overview splits wall-clock time into tool execution, visible output, and a model/orchestration remainder.
- The timeline can be viewed as a network-style waterfall, parallel tracks, or a proportional flame allocation.
- Selecting an event opens its recorded metadata. For tool calls this includes the input and output preview; for reasoning events it includes summary or content that Codex persisted as text.
- Separate views group calls by tool, Skill, MCP server, and token usage.

TurnScope does not claim to measure private model reasoning directly. The model/orchestration number is what remains after known tool and visible-output intervals are removed. It can include transport, queueing, context processing, reasoning, and client-side orchestration.

## Open a session

Run `turnscope` with no arguments to use the session picker, or jump straight to a session:

```bash
turnscope --latest
turnscope --thread THREAD_ID
turnscope --thread THREAD_ID --turn 0
```

The turn index is zero-based. Without `--turn`, TurnScope opens the latest turn.

Other useful options:

```bash
turnscope --latest --plain                 # print a text report
turnscope --codex-home /path/to/codex-home # read another state directory
turnscope --no-motion                      # disable animation
turnscope --version
```

## Timeline keys

| Key | Action |
| --- | --- |
| `v` | Cycle through Waterfall, Tracks, and Flame Allocation |
| `j/k`, `↑/↓`, `,/.` | Select an event |
| `h/l` | Pan the time window |
| `+/-` | Zoom around the selected event |
| `f` | Focus the selected event; press again to fit the turn |
| `/` | Filter by event, tool, Skill, MCP server, detail text, or call ID |
| `c` | Show only duration-bearing events |
| `Enter` | Open or close the event inspector |
| `Tab`, `Shift+Tab` | Move between inspector panes |
| `s`, `i`, `o` | Open Summary, Input, or Output |
| `PgUp/PgDn`, `Ctrl+U/Ctrl+D`, `Home/End` | Scroll the inspector |

Use `←/→` or `1`–`6` to change the main view, `[`/`]` to change turns, `r` to reload the data, and `Esc` to step back.

## Timing notes

Tool wall time is the union of all tool intervals, so parallel calls count once. Tool cumulative time is the simple sum and may therefore be larger.

Visible output runs from `response.content_part.added` to `response.output_text.done` when both telemetry events are present. Flame Allocation is derived from recorded durations; it is not a sampled CPU flame graph.

Missing telemetry stays missing. TurnScope shows a dash rather than inventing a timestamp.

## Files read

TurnScope correlates the following local data:

```text
~/.codex/sessions/**/rollout-*.jsonl
Codex thread index
logs_2.sqlite
```

SQLite is opened in read-only/query-only mode. Each tool result keeps up to 64 KiB as an in-memory preview while the inspector still reports the recorded full size. Encrypted reasoning payloads are not decoded.

Prompts, tool arguments, output, and local paths can contain secrets. Check the inspector before copying its contents or sharing a screenshot.

## Development

```bash
make test
go test -race ./...
go vet ./...
make build
```

Contribution notes are in [CONTRIBUTING.md](CONTRIBUTING.md). Security reports should follow [SECURITY.md](SECURITY.md).

TurnScope is released under the [MIT License](LICENSE). It is an independent project and is not affiliated with OpenAI.
