# Codex CLI 支持设计（短版）

- 日期：2026-11-26 · 状态：待用户审批 · 基于主设计 v2（驱动官方 CLI 查询，0 token，不读 token）

## 实测（codex-cli 0.169.0）
- `codex app-server` 是官方 CLI 自带的 JSON-RPC（stdio，每行一个 JSON）服务。依次发送：
  `{"method":"initialize","id":0,"params":{"clientInfo":{"name":"quotawatcher","title":"QuotaWatcher","version":"0.1.0"}}}`、
  `{"method":"initialized"}`、`{"method":"account/rateLimits/read","id":1}`、`{"method":"account/read","id":2,"params":{}}`
- `id:1` 返回 `rateLimits.primary`（`windowDurationMins:300` = 5 小时）与 `secondary`（`10080` = 每周），各含 `usedPercent`、`resetsAt`（Unix 秒），以及 `planType`、`credits.balance`、`rateLimitResetCredits`（可用的免费重置次数）。`rateLimitsByLimitId` 可能包含多个限额（按 limitId 分组）。
- `id:2` 返回 `account.email`、`account.planType`、`account.type`（`chatgpt` / API key）。
- 不调用模型、不消耗配额；请求由官方客户端用自己的登录发出。stdin 关闭后服务会立即退出，需保持 stdin 打开直到收到两个响应。
- 多目录：官方用 `CODEX_HOME` 环境变量指定配置目录（initialize 响应中回显 `codexHome`）。

## 设计
- 新提供商 `codex-cli`（显示名 "Codex CLI"，可执行文件 `codex`）。看板分区顺序：Antigravity CLI、Claude Code、Codex CLI。
- 默认位置：`~/.codex`，以及应用启动时 `CODEX_HOME` 指向的目录（若存在且不同）。手动添加校验：目录内有 `config.toml` 或 `auth.json`（只判断存在，不读内容）。
- 运行：`codex app-server`，工作目录为应用专用 workdir；非默认目录设置 `CODEX_HOME=<目录>`，默认目录移除该变量（与 Claude 的处理一致）。
- Runner 扩展为支持"会话式"提供商：提供商给出要写入 stdin 的请求行与"何时结束"的判定（收到 id 1 与 id 2 的响应）；Runner 保持 stdin 打开、逐行读取 stdout，满足条件后结束进程；仍受 60 秒超时与进程组清理约束。
- 解析：每个 limitId 一组（`codex` → 组名 "Codex"，其他用 `limitName` 或 limitId）；`primary` → "5 小时"（Kind `5h`），`secondary` → "每周"（Kind `week`）；窗口时长不是 300/10080 时按时长生成标签（如"2 小时"/"30 天"），Kind 为空。`credits.balance` 与可用免费重置次数放进悬停提示。
- 账号：来自本次运行 `account/read` 的结果（邮箱、套餐），不读 `auth.json`。为此 `ParseResult` 增加可选 `Account`，有值时优先于 `ReadAccount`。API key 模式（`account.type` 非 chatgpt 或无 rateLimits）→ "未登录或非订阅模式"。
- 悬浮窗默认行（B）同样适用：每个 Codex 账号一行"5h / 周"。

## 非目标
- 不展示 credits 消费明细，不提供"使用免费重置"等任何会改变账号状态的操作。
