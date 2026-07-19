<p align="center">
  <img src="docs/turnscope-preview.svg" alt="TurnScope timeline and event inspector" width="100%">
</p>

<h1 align="center">TurnScope</h1>

<p align="center"><strong>A local observability TUI for Codex sessions.</strong></p>

<p align="center">
  <a href="https://github.com/tageecc/turnscope/actions/workflows/ci.yml"><img src="https://github.com/tageecc/turnscope/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-5EEAD4.svg" alt="MIT License"></a>
  <img src="https://img.shields.io/badge/Go-1.26-82AAFF.svg" alt="Go 1.26">
</p>

<p align="center"><a href="README.zh-CN.md">简体中文</a></p>

TurnScope turns local Codex rollout events and telemetry into an inspectable
trace. It answers the practical question behind a slow task: **where did the
time go?**

Everything runs locally. TurnScope opens Codex state read-only and sends no
telemetry of its own.

## Highlights

- **Critical-path overview** — total duration, first token, first visible text,
  model/orchestration residual, tool wall time, and visible output time.
- **Three timeline views** — Chrome-style waterfall, Perfetto-style tracks, and
  a derived flame-allocation view.
- **Event inspector** — persisted reasoning summaries, prompts, agent messages,
  formatted tool input/output, call IDs, Skill attribution, MCP routing, status,
  and timing.
- **Interactive trace navigation** — select, filter, zoom, pan, focus, and
  inspect without leaving the terminal.
- **Tool, Skill, and MCP breakdowns** — handler duration, cumulative and
  non-overlapping wall time, direct/inferred Skill attribution, server calls,
  readiness, and cache state.
- **Token diagnostics** — input, cached input, visible output, reasoning output,
  context utilization, and per-turn trends.
- **Terminal-native rendering** — responsive layouts, restrained motion, and no
  forced background color.

## Install

Requirements: Go 1.26 or newer and local Codex session data.

```bash
go install github.com/tageecc/turnscope/cmd/turnscope@latest
```

Or build from source:

```bash
git clone https://github.com/tageecc/turnscope.git
cd turnscope
make build
./turnscope
```

## Quick start

Open the session picker:

```bash
turnscope
```

Open the latest session or a known thread:

```bash
turnscope --latest
turnscope --thread THREAD_ID
```

Inspect a specific zero-based turn or print a plain-text report:

```bash
turnscope --thread THREAD_ID --turn 0
turnscope --latest --plain
```

Use another Codex state directory or disable motion:

```bash
turnscope --codex-home /path/to/codex-home
turnscope --no-motion
```

## Timeline controls

| Key | Action |
| --- | --- |
| `v` | Cycle Waterfall → Tracks → Flame Allocation |
| `j/k`, `↑/↓`, `,/.` | Select events |
| `h/l` | Pan the visible time window |
| `+/-` | Zoom around the selected event |
| `f` | Focus the selected event / fit the full turn |
| `/` | Filter events, tools, Skills, MCP servers, details, or call IDs |
| `c` | Toggle critical/duration-bearing events |
| `Enter` | Open or close the event inspector |
| `Tab`, `Shift+Tab` | Cycle inspector panes |
| `s`, `i`, `o` | Jump to Summary, Input, or Output |
| `PgUp/PgDn`, `Ctrl+U/Ctrl+D`, `Home/End` | Scroll inspector content |

Use `←/→` or `1`–`6` to switch main views, `[`/`]` to change turns, `r`
to refresh, and `Esc` to move back through the current context.

## What the timings mean

- **Tool wall time** is the union of tool execution intervals. Parallel calls
  are counted once on the critical path.
- **Tool cumulative** is the sum of individual tool durations and can include
  overlapping work.
- **Visible output** spans `response.content_part.added` through
  `response.output_text.done` when those telemetry events exist.
- **Model / orchestration** is residual wall time after tool critical-path and
  visible-output intervals. It includes request transport, server wait, context
  processing, model reasoning, and client orchestration.
- **Flame Allocation** is a proportional derived view, not a sampled CPU call
  stack.

## Data sources and privacy

TurnScope correlates:

- `~/.codex/sessions/**/rollout-*.jsonl`
- the Codex thread index
- `logs_2.sqlite` and its nanosecond telemetry

SQLite databases are opened read-only/query-only. Tool output is retained as a
64 KiB in-memory preview per call; the inspector reports the complete recorded
size for larger payloads. Reasoning detail contains plaintext summary/content
persisted by Codex. Encrypted reasoning payloads stay outside the text pane.

Tool payloads, prompts, and paths may contain sensitive data. Review screenshots
and copied inspector text before sharing them.

## Development

```bash
make test
go test -race ./...
go vet ./...
make build
```

See [CONTRIBUTING.md](CONTRIBUTING.md) and [SECURITY.md](SECURITY.md).

## License

[MIT](LICENSE)

TurnScope is an independent open-source project and is not affiliated with or
endorsed by OpenAI. Codex is a trademark of its respective owner.
