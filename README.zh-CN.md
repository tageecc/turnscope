<p align="center">
  <img src="docs/turnscope-preview.svg" alt="TurnScope 时间线与事件详情" width="100%">
</p>

<h1 align="center">TurnScope</h1>

<p align="center"><strong>本地运行的 Codex 会话可观测性 TUI。</strong></p>

<p align="center"><a href="README.md">English</a></p>

TurnScope 把 Codex 本地 rollout 与纳秒级 telemetry 关联为可交互 Trace，
用来回答一个最实际的问题：**一次任务的时间究竟花在了哪里？**

全部分析都在本机完成，Codex 数据库以只读模式打开，TurnScope 自身不上传
telemetry。

## 功能

- **关键路径总览**：总耗时、首 Token、首段可见文本、模型/编排残差、Tool
  wall time 与输出窗口。
- **三种时间线**：Chrome Network 风格 Waterfall、Perfetto 风格 Tracks，以及
 派生的 Flame Allocation。
- **事件详情抽屉**：查看落盘的 reasoning summary、用户输入、Agent 消息、
  Tool 出入参、Call ID、Skill 归因、MCP 路由、状态和耗时。
- **完整交互**：事件选择、筛选、缩放、平移、聚焦和长内容翻页均在终端内完成。
- **Tool / Skill / MCP 分析**：handler duration、累计耗时、去重 wall time、
  direct/inferred Skill 归因和 MCP readiness/cache 状态。
- **Token 分析**：input、cached input、visible output、reasoning output、上下文
 占用与跨 Turn 趋势。
- **终端原生渲染**：响应式布局、克制动效，并沿用终端自身背景。

## 安装

需要 Go 1.26 或更高版本，并且本机已有 Codex 会话数据。

```bash
go install github.com/tageecc/turnscope/cmd/turnscope@latest
```

从源码构建：

```bash
git clone https://github.com/tageecc/turnscope.git
cd turnscope
make build
./turnscope
```

## 使用

```bash
turnscope                         # 打开会话选择器
turnscope --latest                # 打开最新会话
turnscope --thread THREAD_ID      # 打开指定会话
turnscope --thread THREAD_ID --turn 0
turnscope --latest --plain        # 输出纯文本报告
turnscope --no-motion             # 关闭动效
```

## Timeline 快捷键

| 按键 | 操作 |
| --- | --- |
| `v` | Waterfall → Tracks → Flame Allocation |
| `j/k`、`↑/↓`、`,/.` | 选择事件 |
| `h/l` | 平移时间窗口 |
| `+/-` | 围绕选中事件缩放 |
| `f` | 聚焦选中事件 / 恢复整个 Turn |
| `/` | 按事件、Tool、Skill、MCP、详情或 Call ID 筛选 |
| `c` | 切换关键耗时事件 |
| `Enter` | 展开或收起详情抽屉 |
| `Tab` / `Shift+Tab` | 切换详情页 |
| `s` / `i` / `o` | Summary / Input / Output |
| `PgUp/PgDn`、`Ctrl+U/Ctrl+D`、`Home/End` | 滚动详情内容 |

主视图使用 `←/→` 或 `1`–`6` 切换，`[`/`]` 切换 Turn，`r` 刷新，
`Esc` 逐层返回。

## 耗时口径

- **Tool wall time**：Tool 执行区间的并集，并行调用在关键路径中只计算一次。
- **Tool cumulative**：各 Tool 时长之和，其中可能包含重叠工作。
- **Visible output**：存在相应 telemetry 时，从
  `response.content_part.added` 到 `response.output_text.done`。
- **Model / orchestration**：总耗时减去 Tool 关键路径与可见输出窗口后的残差，
 包含请求传输、服务端等待、上下文处理、模型推理和客户端编排。
- **Flame Allocation**：按比例派生的分配视图，并非 CPU 采样调用栈。

## 数据与隐私

TurnScope 会关联：

- `~/.codex/sessions/**/rollout-*.jsonl`
- Codex thread index
- `logs_2.sqlite` 中的纳秒级 telemetry

SQLite 以 read-only/query-only 模式打开。每次 Tool 调用在内存中保留 64 KiB
Output 预览，详情中会显示完整落盘大小。Reasoning 面板展示 Codex 实际落盘的
明文 summary/content；加密 reasoning payload 保持原始加密状态。

Tool 参数、Prompt 和本地路径可能包含敏感信息，分享截图或复制详情前请先检查。

## 开发

```bash
make test
go test -race ./...
go vet ./...
make build
```

项目采用 [MIT License](LICENSE)。TurnScope 是独立开源项目，与 OpenAI 无隶属或
背书关系。
