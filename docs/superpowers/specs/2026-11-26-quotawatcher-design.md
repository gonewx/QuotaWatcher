# QuotaWatcher 设计文档（修订版 v2）

- 日期：2026-11-26
- 状态：待用户审批（v1 的"statusline 被动采集"方案已被用户否决，见第 3 节）
- 参考项目：[AntigravityQuotaWatcherDesktop (Float)](https://github.com/wusimpl/AntigravityQuotaWatcherDesktop)
- 技术栈：当前项目骨架 —— mygo v0.10.0（Go 后端 + Vite/TypeScript 前端，`mygo generate` 生成 `src/mygo.ts` 类型绑定）

> 标注约定：**【用户决定】** 为用户在讨论中明确拍板的内容；**【设计者决定】** 为我做的取舍，用户可推翻；**【待实测】** 为尚未在本机验证、需在实施第一步确认的假设。

## 1. 意图与动机

用户同时使用多个 AI 编程工具的**官方订阅**（Antigravity、Claude Code），同一工具常以不同配置目录安装多份（如 Claude Code 通过 `CLAUDE_CONFIG_DIR` 区分 `~/.claude`、`.claude-pro`、`.claude-sig`，各自登录不同账号）。需要一个桌面看板集中查看每个账号的订阅配额剩余与重置时间。

两个硬性诉求：
1. **不能给账号带来封号风险。** Anthropic 2026 年明确订阅 OAuth token 仅限官方客户端使用；Google 对在第三方工具中使用 Antigravity 登录凭证有自动封禁先例。
2. **不需要先去用 CLI，打开看板应用就能看到最新状态。**【用户决定】

## 2. 目标 / 非目标 / 反目标

**目标**
- 展示官方订阅配额：Claude Code 的"当前会话（5 小时）/ 本周（全部模型）/ 本周（特定模型）"；Antigravity 的各配额组（Gemini 组为主，"Claude and GPT" 为其中一组），每组 5 小时与每周两个窗口。【用户决定】
- 支持同一提供商多个账号、多个配置目录（多份安装）。【用户决定】
- 刷新频率可配置。【用户决定】
- 提供商以可扩展方式接入（Go 侧 provider 接口），首批 Claude Code、Antigravity CLI。

**非目标**
- 不展示第三方中转站 / API key 余额。【用户决定】
- 不自动扫描磁盘寻找配置目录，只看默认位置 + 手动添加。【用户决定】
- 第一期不做 Antigravity IDE、悬浮窗、低额度通知。【设计者决定，列入第二期】

**反目标**
- 应用自身读取或使用任何 OAuth/access token，或自行向官方服务发起网络请求。
- 修改用户任何 CLI 配置文件（`settings.json` 等）。
- 刷新导致消耗模型配额（必须是 0 token 的本地命令）。
- 刷新在用户的项目目录或会话历史里留下痕迹。

## 3. 方案对比

| 方案 | 做法 | 结论 |
|---|---|---|
| A. 应用直接查询 | 读本地 token，由应用调用官方用量接口 | 否决：属于"第三方工具使用订阅 token"，有封号风险 |
| B. 应用内登录（Float 式） | 应用自行 OAuth 登录调接口 | 否决：风险最高，且不支持多目录 |
| C. statusline 被动采集（v1） | 串接 statusline 命令落盘 CLI 交来的 JSON | 否决：只有在 CLI 被使用时才更新，不满足"打开看板即可看到最新状态"；且需改用户 settings |
| **D. 驱动官方 CLI 的查询命令（选定）** | 应用以非交互方式运行官方 CLI 自带的用量命令（Claude `/usage`、agy `/quota`），解析其输出 | 网络请求由官方客户端用自己的登录发出，等同用户手动敲命令；0 token；不改配置；打开应用即可刷新 |

**【用户决定】选 D。** 对外表述为"应用不使用 token、不自行联网、只运行官方 CLI 的本地用量命令"，不表述为"零风险"。刷新频率默认适中以避免高频调用。

## 4. 已确认的事实（2026-11-26 本机实测）

**Antigravity CLI（agy）**
- `agy -p "/quota" --output-format json` 返回 JSON，`usage` 全为 0、`num_turns: 0`。结构：
  ```json
  {"status":"SUCCESS","response":"<制表符分隔的文本>","command":{"name":"usage","data":{
    "description":"...",
    "groups":[{"name":"Gemini Models","description":"Models within this group: ...",
      "buckets":[{"id":"gemini-weekly","name":"Weekly Limit Remaining","description":"...","window":"weekly","remaining_fraction":0.39,"reset_time":"2026-12-03T07:14:44Z"},
                 {"id":"gemini-5h","name":"Five Hour Limit Remaining","window":"5h","remaining_fraction":0,"reset_time":"2026-11-27T02:41:54Z"}]},
     {"name":"Claude and GPT models","buckets":[{"id":"3p-weekly",...},{"id":"3p-5h","remaining_fraction":1,"reset_time":"1970-01-01T00:00:00Z"}]}]}}}
  ```
  - `reset_time` 为 `1970-01-01T00:00:00Z` 表示该窗口未开始计时（未知重置时间）。
  - bucket 的 `description` 是可直接展示的人话说明（如"已触达 5 小时上限，2 小时 57 分后恢复"）。
  - 分组由官方给出，**无需我们按模型名推断**。
- 配置位于 `~/.gemini/antigravity-cli/`；二进制含隐藏参数 `--app_data_dir=`、`--cli_dir_name=`。账号身份候选：`~/.gemini/google_accounts.json` 的 `active`。

**Claude Code（v2.1.332）**
- `claude -p "/usage" --output-format json --no-session-persistence --strict-mcp-config` 约 4.3 秒，返回 `local_command:"usage"`、`total_cost_usd:0`、全部 token 为 0。`result` 为文本：
  ```
  You are currently using your subscription to power your Claude Code usage

  Current session: 3% used · resets Nov 26, 8pm (America/Los_Angeles)
  Current week (all models): 94% used · resets Nov 29, 5pm (America/Los_Angeles)
  Current week (Fable): 1% used · resets Nov 29, 5pm (America/Los_Angeles)

  What's contributing to your usage? ...（本机统计，忽略）
  ```
  - 多目录：用环境变量 `CLAUDE_CONFIG_DIR=<目录>` 运行即可。
  - 账号身份：`.claude.json` 的 `oauthAccount`（`accountUuid`、`organizationUuid`、`emailAddress`、`planDisplayName`）；默认目录 `~/.claude` 的该文件位于 `~/.claude.json`，其他目录位于目录内。
- `~/.claude-sig` 是 `~/claude-profiles/.claude-sig` 的软链接 —— 同一目录可能以不同路径出现。

**mygo v0.10**：支持托盘（`mygo.NewTray`、`SetMenu`、`OnClick`）、单实例锁、`Event.Broadcast`、绑定方法返回 error（前端 `isCallError`）、开机自启（`App.SetOpenAtLogin`）。

**【待实测】**（实施计划第一步）
1. agy 多目录：`--app_data_dir=<dir>` 或以 `HOME=<root>` 运行，哪种能让 agy 使用指定目录的登录与配置。若都不行，agy 只支持默认目录，手动添加 agy 目录时提示不支持。
2. Claude `/usage` 在以下状态的输出：未登录、API key 模式（非订阅）、会话窗口未开始（可能无 "resets" 部分）、Team/Enterprise 账号。用于完善解析与错误提示。
3. Claude `--bare` 是否可用于 `/usage`（可跳过用户 hooks/插件加速启动）；若会导致无法使用订阅登录则不用。
4. 从桌面环境（非终端）启动应用时 `PATH` 是否能找到 `claude` / `agy`。

## 5. 设计

### 5.1 总体结构

```
QuotaWatcher 应用（mygo）
 ├─ 调度器：启动时 / 定时 / 手动 → 对每个实例排队刷新（全局并发 2）
 │     └─ Runner：在隔离工作目录中运行官方 CLI 用量命令（带超时）
 │           claude:  CLAUDE_CONFIG_DIR=<dir> claude -p "/usage" --output-format json --no-session-persistence --strict-mcp-config
 │           agy:     agy -p "/quota" --output-format json [多目录参数待实测]
 │     └─ Provider.Parse → 统一的 QuotaWindow 列表
 ├─ 结果缓存：state/<实例ID>.json（启动即显示上次结果，再刷新）
 ├─ 聚合 → 看板视图模型 → 事件广播给前端
 └─ 托盘摘要
```

### 5.2 实例与配置目录 —— 【用户决定：不自动扫描】

- **实例** = 一个提供商的一个配置目录。
- 默认位置：Claude `~/.claude`，以及应用启动时 `CLAUDE_CONFIG_DIR` 指向的目录（若存在）【设计者决定】；agy `~/.gemini/antigravity-cli`。目录存在即作为默认实例出现，可重命名、可停用，不可删除。
- 其他目录在"实例管理"中**手动添加**：路径 + 提供商 + 显示名。校验：Claude 目录需有 `settings.json` 且有 `projects/` 或 `.claude.json` 或 `.credentials.json`（只判断存在，不读内容）；agy 视多目录实测结果而定。
- 实例 ID 由提供商 + `filepath.EvalSymlinks` 后的真实路径哈希得到，软链接与真实路径视为同一实例，重复添加被拒绝。
- 每个实例可**停用**（不刷新、不显示）。

### 5.3 刷新与调度 —— 【用户决定：频率可配置】

- 全局刷新间隔：默认 **15 分钟**，可选 5 / 10 / 15 / 30 / 60 / 120 分钟或"仅手动"。下限 5 分钟。【设计者决定：默认值与选项】
- 每个实例可覆盖全局间隔（同样的选项 + "跟随全局"）。
- 触发：应用启动时全部刷新一次；按各自间隔定时刷新；看板"全部刷新"按钮；卡片上"刷新此项"按钮；托盘"立即刷新"。
- 同一实例同一时刻只有一个刷新在跑；全局最多 2 个并发 CLI 进程；单次超时 60 秒。
- 系统从休眠唤醒或间隔到期但上次刷新失败时，按下一个周期正常重试，不做快速重试风暴。【设计者决定】

### 5.4 Runner（运行官方 CLI）

- 可执行文件定位：设置中可为每个提供商指定绝对路径；未指定时依次尝试用户 shell 的 PATH（`$SHELL -ilc`，失败再用 `-lc`；结果缓存，CLI 找不到或运行失败时重新读取）、`exec.LookPath`、常见安装位置。运行 CLI 时子进程也使用合并后的 PATH。找不到时卡片显示"未找到 claude/agy 可执行文件，请在设置中指定"。
- 工作目录：`<数据目录>/workdir`（专用空目录），避免在用户项目中留下记录；Claude 额外使用 `--no-session-persistence`。
- 环境：继承应用环境，Claude 实例额外设置 `CLAUDE_CONFIG_DIR=<实例真实路径>`（默认目录 `~/.claude` 也显式设置，行为一致）。
- 输出：只解析 stdout 的 JSON；stderr 仅用于错误信息（截断 500 字）。
- 错误分类：未找到可执行文件 / 超时 / 非 0 退出 / JSON 无法解析 / 未登录或非订阅（来自 CLI 返回内容）/ 解析不出任何窗口。错误不清除上次成功数据，卡片显示"上次成功：X 分钟前" + 错误原因。

### 5.5 解析

- **agy**：直接读 `command.data.groups[].buckets[]`：组名用 `group.name`，窗口 Key = `bucket.id`，Label 按 `window` 映射（`5h`→"5 小时"，`weekly`→"每周"，其他原样），`UsedPercent = (1 - remaining_fraction) * 100`，`reset_time` 为 1970 纪元时视为未知；`bucket.description` 作为悬停提示。组顺序按官方返回顺序（Gemini 在前）。
- **Claude**：逐行匹配 `^(?P<label>[^:]+): (?P<pct>\d+(?:\.\d+)?)% used(?: · resets (?P<reset>.+?) \((?P<tz>[^)]+)\))?$`。
  - Key 由 label 归一化：`Current session`→`session`（Label "当前会话（5 小时）"），`Current week (all models)`→`week_all`（"本周 · 全部模型"），`Current week (X)`→`week_<x>`（"本周 · X"），其余→ label 的 slug，原文作为 Label。
  - 重置时间：用 `time.LoadLocation(tz)` 解析 `Jan 2, 3pm` / `Jan 2, 3:04pm` 两种格式；年份取"距抓取时间最近的未来时间"（跨年时自动 +1 年）。解析失败则重置时间未知。
  - 全部在一个组 "Claude"。
  - 解析不出任何窗口但命令成功时，把 `result` 前 5 行原文作为卡片内容显示（兜底，防 CLI 文案改版）。

### 5.6 结果缓存与聚合

- `state/<实例ID>.json`：`{ instanceId, account, windows[], fetchedAt, lastError, lastErrorAt, rawFallback }`。成功时整体替换 windows（CLI 返回的是完整快照，无需按窗口合并）；失败时只更新 `lastError*`。
- 账号身份每次刷新时读取本地 `.claude.json` / `google_accounts.json`（只读，不含 token 的字段）。
- 卡片以**账号**为单位：同一提供商下账号键相同的实例合并为一张卡，取 `fetchedAt` 最新的结果，底部列出来源目录。Claude 账号键 = `accountUuid:organizationUuid`（邮箱仅显示）；agy 账号键 = 邮箱。无法识别账号的实例单独成卡。
- 过了重置时间的窗口：显示为 0% 已用并标"（推测）"，直到下次刷新。
- 陈旧：`fetchedAt` 距今超过 max(3 × 该实例刷新间隔, 1 小时) 时显示为陈旧样式；"仅手动"的实例不判陈旧。【设计者决定】

### 5.7 Provider 抽象（Go）

```go
type Provider interface {
    ID() string; Name() string            // "claude-code" / "antigravity-cli"
    BinaryName() string                   // "claude" / "agy"
    DefaultDirs() []string
    ValidateDir(dir string) error
    ReadAccount(dir string) (Account, error)
    Command(dir string) (args []string, env []string) // 不含可执行文件本身
    Parse(stdout []byte, fetchedAt time.Time) (ParseResult, error)
}
type ParseResult struct { Windows []QuotaWindow; RawFallback string }
type QuotaWindow struct {
    Key, Group, Label, Hint string // Hint: 悬停说明
    UsedPercent float64            // 0-100，统一"已用"口径
    ResetsAt    *time.Time         // nil = 未知
    Order       int
}
```

### 5.8 界面

**主窗口：看板**
```
┌ QuotaWatcher ─────────────────── [全部刷新] [看板|实例管理|设置] ┐
│ Antigravity CLI                                                  │
│ ┌ alice@gmail.com ────────────────────── 3 分钟前 ⟳ ┐           │
│ │ Gemini Models        5 小时 ██████████ 100% 2小时57分后 │       │
│ │                      每周   ██████░░░░  61%  6天后     │       │
│ │ Claude and GPT models 5 小时 ░░░░░░░░░░   0%  —        │       │
│ │                      每周   █████░░░░░  50%  6天10小时后│       │
│ │ 来源: 默认 (~/.gemini/antigravity-cli)                 │       │
│ └────────────────────────────────────────────────────────┘       │
│ Claude Code                                                      │
│ ┌ bob@x.com · Max ─── 刚刚 ⟳ ┐  ┌ pro@y.com · Pro ── 刷新失败 ⚠ ┐ │
│ │ 当前会话   ░░░░  3%  8pm 重置│  │ 当前会话  ███░ 77%（1小时前）│ │
│ │ 本周·全部  █████ 94% 3天后   │  │ 未登录：请在该目录运行 claude │ │
│ │ 本周·Fable ░░░░  1%  3天后   │  │ 来源: .claude-pro            │ │
│ │ 来源: .claude-sig            │  └──────────────────────────────┘ │
│ └──────────────────────────────┘                                  │
└──────────────────────────────────────────────────────────────────┘
```
（进度条显示**已用**比例；颜色阈值按已用：<50% 绿、50–80% 黄、≥80% 红，阈值可设置。）
- 刷新中卡片显示旋转图标；倒计时前端每分钟本地重绘。

**实例管理**：列出所有实例（提供商、显示名、真实路径、账号、启用状态、刷新间隔、最后刷新时间/错误），操作：添加目录、重命名、启用/停用、设置间隔、立即刷新、删除（仅手动添加的）。

**设置**：全局刷新间隔、颜色阈值、各提供商可执行文件路径、开机自启、关闭窗口时驻留托盘（默认开）。

**托盘**：菜单含"打开看板"、"立即刷新"、各账号最紧张窗口的摘要行（如 `Claude · bob · 本周 94%`）、"退出"；ToolTip 为最紧张一行。单实例锁，二次启动唤起窗口。

### 5.9 存储位置

- 应用配置：`os.UserConfigDir()/quotawatcher/config.json`（实例列表 + 设置）
- 结果缓存：`<数据目录>/state/<实例ID>.json`
- CLI 工作目录：`<数据目录>/workdir/`
- 数据目录：Linux `$XDG_DATA_HOME/quotawatcher` 或 `~/.local/share/quotawatcher`；macOS `~/Library/Application Support/QuotaWatcher`；Windows `%LOCALAPPDATA%\QuotaWatcher`。

### 5.10 平台

第一期以 Linux 验证；macOS / Windows 保持可编译（Windows 下可执行文件名带 `.exe`，登录 shell 解析跳过）。

## 6. 第二期（不在本期范围）

- Antigravity IDE（未验证）；Float 式悬浮窗；低额度系统通知；用量历史曲线。

## 7. 留给实施者的事项

- 前端是否引入框架（骨架为原生 TS），建议保持轻量。
- 设置/实例管理的交互细节与样式。
- 测试：两个 provider 的解析用 Task 1 抓取的真实输出做 fixture（脱敏）；Runner 用假的可执行脚本测试超时/退出码/环境变量/工作目录；调度器用可注入时钟测试。
