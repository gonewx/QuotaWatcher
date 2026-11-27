# 实测结论（Task 1，2026-11-26）

命令均在专用空工作目录中运行，stdin 重定向到 /dev/null。

## Claude Code（v2.1.332）

1. 订阅模式：`result` 含 `Current session: N% used · resets <Mon D, h[:mm]am|pm> (<IANA 时区>)`、`Current week (all models): ...`、可选 `Current week (<模型>): ...`，其后是 "What's contributing to your usage?" 本机统计（解析时忽略）。fixture：`claude-usage.json`（含 Fable 行）、`claude-usage-pro.json`（含 `6:39pm` 分钟格式、无 Fable 行）。
2. 未登录 / 非订阅（API key、第三方路由）模式：`is_error:false`、`local_command:"usage"`，`result` 是 `Estimated cost: ... Total duration ... Usage: ...` 的费用摘要，**不含任何 Current 行**。判据：无窗口行且含 `Estimated cost:` → `ErrNotLoggedIn`（"未登录或非订阅模式"）。fixture：`claude-usage-notloggedin.json`（空配置目录）；`~/.claude`（无 oauthAccount，走第三方路由）输出相同。
3. **默认目录不能显式设置 `CLAUDE_CONFIG_DIR=~/.claude`**：显式设置时 Claude 改读 `~/.claude/.claude.json`（而非 `~/.claude.json`），并会**新建**该文件。→ 默认目录运行时必须**移除**环境中的 `CLAUDE_CONFIG_DIR`；其他目录才设置它。
4. stdin 未重定向时 CLI 会等待 3 秒并打印警告 → Runner 必须让 stdin 为 /dev/null。
5. 每次运行 CLI 会更新该配置目录的 `.claude.json` 启动计数等字段（与用户手动运行 CLI 相同的正常行为）。
6. `--bare` 未启用（不需要；当前约 4 秒可接受）。

## Antigravity CLI（agy）

1. `agy -p /quota --output-format json` 结构见设计 4 节；fixture：`agy-quota.json`。
2. 多目录：`--app_data_dir=` 只接受相对路径；`HOME=<空目录>` 运行**仍返回默认账号的配额**（登录凭证不在 `~/.gemini` 中，推测在系统钥匙串）。结论：**agy 无法按目录隔离账号**，每个系统用户只有一个 agy 账号。→ agy 只支持默认实例；手动添加 agy 目录时报错"Antigravity CLI 的登录与目录无关，只支持默认位置"。
3. 账号身份：`~/.gemini/google_accounts.json` 的 `active`（邮箱）。
