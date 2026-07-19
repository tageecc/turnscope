# TurnScope

[![CI](https://github.com/tageecc/turnscope/actions/workflows/ci.yml/badge.svg)](https://github.com/tageecc/turnscope/actions/workflows/ci.yml) [![MIT License](https://img.shields.io/badge/license-MIT-5EEAD4.svg)](LICENSE) · [English](README.md)

Codex 一直显示“运行中”时，我想知道的往往不是它有没有在跑，而是时间卡在了哪里：模型、Shell 命令、MCP 调用，还是输出阶段？

TurnScope 就是为这个问题写的。它直接读取 Codex 留在本机的会话数据，用 TUI 把一次任务的耗时拆开看。没有常驻进程，不需要浏览器，也不会上传 telemetry。

![TurnScope 时间线与事件详情](docs/turnscope-preview.svg)

## 安装

需要 Go 1.26 或更高版本，并且本机至少运行过一次 Codex 会话。

```bash
go install github.com/tageecc/turnscope/cmd/turnscope@latest
turnscope --latest
```

也可以从源码构建：

```bash
git clone https://github.com/tageecc/turnscope.git
cd turnscope
make build
./turnscope --latest
```

## 能看到什么

- Overview 把总耗时拆成 Tool 执行、可见输出和 Model / orchestration 残差。
- Timeline 有 Waterfall、Tracks 和 Flame Allocation 三种看法。
- 选中事件后可以打开详情。Tool 事件会显示入参和 Output 预览；Reasoning 事件只显示 Codex 实际落盘的文本 summary/content。
- Tools、Skills、MCP、Tokens 页面用不同维度汇总同一轮数据。

这里有一个重要边界：TurnScope 并不是直接测量模型内部的推理时间。Model / orchestration 是扣除已知 Tool 区间和可见输出区间后的剩余时间，其中还可能包括传输、排队、上下文处理和客户端编排。

## 打开会话

直接运行 `turnscope` 会进入会话选择器。也可以跳过选择器：

```bash
turnscope --latest
turnscope --thread THREAD_ID
turnscope --thread THREAD_ID --turn 0
```

Turn 从 0 开始编号；没有传 `--turn` 时，默认打开最后一轮。

几个常用选项：

```bash
turnscope --latest --plain                 # 打印纯文本报告
turnscope --codex-home /path/to/codex-home # 读取另一份 Codex 状态目录
turnscope --no-motion                      # 关闭动效
turnscope --version
```

## Timeline 快捷键

| 按键 | 操作 |
| --- | --- |
| `v` | 在 Waterfall、Tracks 和 Flame Allocation 之间切换 |
| `j/k`、`↑/↓`、`,/.` | 选择事件 |
| `h/l` | 平移时间窗口 |
| `+/-` | 围绕当前事件缩放 |
| `f` | 聚焦当前事件；再次按下恢复整轮视图 |
| `/` | 按事件、Tool、Skill、MCP、详情文本或 Call ID 筛选 |
| `c` | 只看有耗时区间的事件 |
| `Enter` | 打开或关闭事件详情 |
| `Tab`、`Shift+Tab` | 切换详情页 |
| `s`、`i`、`o` | 打开 Summary、Input 或 Output |
| `PgUp/PgDn`、`Ctrl+U/Ctrl+D`、`Home/End` | 滚动详情 |

主页面用 `←/→` 或 `1`–`6` 切换，`[`/`]` 切换 Turn，`r` 重新读取数据，`Esc` 返回上一层。

## 耗时怎么算

Tool wall time 取所有 Tool 执行区间的并集，所以并行调用只算一次。Tool cumulative 则直接累加每次调用，数值可能更大。

如果 telemetry 完整，Visible output 从 `response.content_part.added` 算到 `response.output_text.done`。Flame Allocation 也是按现有时长推导出的比例图，并不是 CPU 采样火焰图。

缺失的 telemetry 会显示为短横线，不会拿推算值填上。

## 读取哪些数据

TurnScope 会关联：

```text
~/.codex/sessions/**/rollout-*.jsonl
Codex thread index
logs_2.sqlite
```

SQLite 使用 read-only/query-only 模式打开。每次 Tool 调用最多在内存中保留 64 KiB Output 预览，详情里仍会标出完整的落盘大小。加密的 Reasoning payload 保持原样。

Prompt、Tool 参数、Output 和本地路径里可能带有敏感信息。复制详情或分享截图前，最好先扫一眼。

## 开发

```bash
make test
go test -race ./...
go vet ./...
make build
```

贡献说明见 [CONTRIBUTING.md](CONTRIBUTING.md)，安全问题请按 [SECURITY.md](SECURITY.md) 提交。

TurnScope 使用 [MIT License](LICENSE)，是独立项目，与 OpenAI 没有隶属关系。
