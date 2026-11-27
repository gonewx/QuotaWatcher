# QuotaWatcher 实施计划（对应设计 v2）

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal：** 基于 mygo 骨架做一个官方订阅配额看板：应用按可配置频率运行官方 CLI 的 0 token 用量命令（Claude `/usage`、agy `/quota`），解析后按账号聚合展示，支持多账号、多配置目录。

**Architecture：** Go 侧分为 provider（命令与解析）、runner（运行 CLI）、store（实例与设置）、cache（结果缓存）、scheduler（定时/手动刷新）、board（聚合视图）六个不依赖 mygo 的内部包；根目录的 mygo 层负责绑定服务、事件广播与托盘；前端为原生 TS。

**Tech Stack：** Go 1.27.4、github.com/egoist/mygo v0.10.0、Vite + TypeScript（原生 DOM）、bun。

**Spec：** `docs/superpowers/specs/2026-11-26-quotawatcher-design.md`（v2，实施者必须同时阅读）

## Global Constraints

- 应用**不得读取任何 token**（`.credentials.json` 只允许 `os.Stat`；`.claude.json` 只读 `oauthAccount` 字段），**不得自行发起网络请求**；唯一的外部动作是运行官方 CLI。
- 运行的命令固定为（多目录参数以 Task 1 实测为准）：
  - Claude：`claude -p /usage --output-format json --no-session-persistence --strict-mcp-config`，环境 `CLAUDE_CONFIG_DIR=<实例真实路径>`
  - agy：`agy -p /quota --output-format json`
- 不得修改用户任何 CLI 配置文件。CLI 工作目录固定为 `<数据目录>/workdir`。
- `internal/...` 不得 import mygo。
- 默认位置只有：Claude `~/.claude`（及应用启动时 `CLAUDE_CONFIG_DIR` 指向的目录）、agy `~/.gemini/antigravity-cli`。不做其他扫描。
- 刷新间隔选项（分钟）：`5,10,15,30,60,120`，`0` 表示仅手动；全局默认 `15`；实例级 `-1` 表示跟随全局。全局并发 2，单次超时 60s。
- 颜色阈值（已用%）：<50 `ok`、50–80 `warn`、≥80 `crit`（可设置）。陈旧阈值 = max(3 × 实例有效间隔, 60 分钟)，仅手动实例不判陈旧。
- 数据目录：Linux `$XDG_DATA_HOME/quotawatcher` 否则 `~/.local/share/quotawatcher`；macOS `~/Library/Application Support/QuotaWatcher`；Windows `%LOCALAPPDATA%\QuotaWatcher`。配置：`os.UserConfigDir()/quotawatcher/config.json`。
- 界面文案简体中文。
- 项目**不是 git 仓库**：各任务"检查点"以 `CGO_ENABLED=0 go test ./...` 全绿为准；不要自行 `git init` 或提交。

## Review Focus

1. **CLI 文案改版 / 意外输出**（Claude `/usage` 多一行、少一行、无 resets 部分）：已识别的行照常显示，全部识别失败时显示原文兜底而非空白。→ Task 2 `TestClaudeParseNoReset`、`TestClaudeParseUnknownLinesFallback`。
2. **从桌面启动时 PATH 中没有 `claude`/`agy`**：给出明确错误并可在设置中指定路径。→ Task 3 `TestResolveBinaryFallbacks`、`TestResolveBinaryNotFound`。
3. **CLI 卡住或极慢**：60s 后被杀掉（含子进程），不阻塞其他实例刷新。→ Task 3 `TestRunTimeoutKillsProcessGroup`；Task 5 `TestSchedulerTimeoutDoesNotBlockOthers`。
4. **某次刷新失败**：保留上次成功数据，仅更新错误信息。→ Task 4 `TestCacheFailureKeepsWindows`。
5. **同一目录以软链接和真实路径各添加一次**：被识别为同一实例。→ Task 4 `TestAddRejectsSymlinkDuplicate`。

---

## 文件结构

```
internal/paths/paths.go           数据/配置目录、state 路径、workdir
internal/model/model.go           Account、QuotaWindow、ParseResult、Instance
internal/provider/provider.go     Provider 接口 + 注册表
internal/provider/claude.go       Claude Code：命令、账号、/usage 文本解析
internal/provider/agy.go          Antigravity CLI：命令、账号、/quota JSON 解析
internal/provider/testdata/*      真实输出 fixture（脱敏）
internal/runner/runner.go         定位可执行文件、运行、超时、错误分类
internal/store/store.go           config.json：实例与设置
internal/cache/cache.go           state/<id>.json 结果缓存
internal/scheduler/scheduler.go   定时与手动刷新、并发控制
internal/board/board.go           聚合为看板视图
app_service.go / app_tray.go / main.go       mygo 层
index.html, src/{main,board,instances,settings,format}.ts, src/style.css
scripts/capture-usage.sh          Task 1 抓取脚本
```

---

### Task 1: 抓取真实输出、回答待实测项

**Files:**
- Create: `scripts/capture-usage.sh`、`internal/provider/testdata/{claude-usage.json,agy-quota.json}`、`docs/superpowers/specs/2026-11-26-capture-findings.md`

- [ ] **Step 1: 写 `scripts/capture-usage.sh <outdir>`**：在 `<outdir>` 下以固定命令（见 Global Constraints）抓取 Claude（对每个传入的 `CLAUDE_CONFIG_DIR`）与 agy 输出，各存一个 `.json`。
- [ ] **Step 2: 抓取并脱敏**：删除 `session_id`、`uuid`、`credential_expires_at`、`conversation_id`；Claude `result` 中 "What's contributing" 之后的本机统计可保留（解析器需忽略它）。存为 fixture。
- [ ] **Step 3: agy 多目录实测**：依次尝试 `agy --app_data_dir=<临时目录> -p /quota --output-format json` 与 `HOME=<临时根> agy -p /quota ...`，观察是否读取指定目录（未登录的空目录应报未登录而不是返回默认账号的配额）。记录结论与 agy 账号身份来源。
- [ ] **Step 4: Claude 边界输出**：用一个空的临时 `CLAUDE_CONFIG_DIR` 运行（未登录），记录输出与退出码；若用户有 API key 模式的目录（如 `~/.claude` 配合第三方 settings）也记录一份。测试 `--bare` 是否仍能输出订阅用量（只记录，不默认启用）。
- [ ] **Step 5: 写 findings**，并把未登录输出另存为 `testdata/claude-usage-notloggedin.json`。若发现与 spec 冲突的事实，**停下并向用户报告**。

---

### Task 2: 模型、路径与 provider 解析

**Files:**
- Create: `internal/model/model.go`、`internal/paths/paths.go`、`internal/provider/{provider,claude,agy}.go`
- Test: `internal/paths/paths_test.go`、`internal/provider/{claude,agy}_test.go`

**Interfaces（Produces）:**
```go
// model
type Account struct { Key, Email, Plan string } // Key 空 = 未识别
type QuotaWindow struct {
    Key, Group, Label, Hint string
    UsedPercent float64
    ResetsAt    *time.Time
    Order       int
}
type ParseResult struct { Windows []QuotaWindow; RawFallback string }
type Instance struct {
    ID, Provider, Dir, Name string
    IsDefault, Disabled     bool
    IntervalMin             int // -1 跟随全局
}
// paths
func DataDir() string; func ConfigFile() string
func StatePath(id string) string; func WorkDir() string
func InstanceID(provider, dir string) (id, realDir string, err error) // EvalSymlinks；id = provider + "-" + sha256(realDir) 前 12 hex
// provider
type Provider interface {
    ID() string; Name() string; BinaryName() string
    DefaultDirs() []string
    ValidateDir(dir string) error
    ReadAccount(dir string) (model.Account, error)
    Command(dir string) (args, env []string)
    Parse(stdout []byte, fetchedAt time.Time) (model.ParseResult, error)
}
var ErrNotLoggedIn = errors.New("未登录或非订阅模式")
func Get(id string) (Provider, bool)
func All() []Provider // antigravity-cli, claude-code
```

- [ ] **Step 1: 写失败测试**
  - `TestInstanceIDSameForSymlink`、`TestDataDirXDG`。
  - `TestAgyParseFixture`：fixture → 4 个窗口；Group 依次 `"Gemini Models"`、`"Claude and GPT models"`；Key 为 bucket id；`gemini-5h` UsedPercent=100；Label `"5 小时"`/`"每周"`；Hint = bucket description。
  - `TestAgyParseEpochResetIsNil`：`reset_time:"1970-01-01T00:00:00Z"` → `ResetsAt==nil`。
  - `TestAgyParseErrorStatus`：`status != "SUCCESS"` → error。
  - `TestClaudeParseFixture`：fixture → Key `session`/`week_all`/`week_fable`，Label `"当前会话（5 小时）"`/`"本周 · 全部模型"`/`"本周 · Fable"`，UsedPercent 3/94/1；`session` 的 ResetsAt = 2026-11-26 20:00 America/Los_Angeles（fetchedAt 取 2026-11-26T07:00:00Z）。
  - `TestClaudeParseYearRollover`：fetchedAt 2026-12-30，`resets Jan 2, 3pm (UTC)` → 2027-01-02T15:00Z。
  - `TestClaudeParseMinutesFormat`：`resets Nov 26, 8:30pm (UTC)`。
  - `TestClaudeParseNoReset`：`Current session: 0% used` → ResetsAt nil。
  - `TestClaudeParseUnknownLinesFallback`：result 无任何匹配行 → Windows 空，RawFallback = 前 5 个非空行。
  - `TestClaudeParseNotLoggedIn`：Task 1 未登录 fixture → `errors.Is(err, ErrNotLoggedIn)`（判据按 findings 写）。
  - `TestClaudeParseIgnoresContributionSection`：“What's contributing” 之后的行不产生窗口。
  - `TestClaudeReadAccountDefaultDir` / `CustomDir`：同 spec 5.6（`Key="a:o"`，Plan=`planDisplayName`）。
  - `TestClaudeCommandEnv`：`Command(dir)` 的 env 含 `CLAUDE_CONFIG_DIR=<dir>`，args 等于 Global Constraints 中的参数。
  - `TestClaudeValidateDir`：spec 5.2 规则。
- [ ] **Step 2: 运行确认失败**：`CGO_ENABLED=0 go test ./internal/...` → FAIL。
- [ ] **Step 3: 实现**。Claude 行正则见 spec 5.5；时间格式 `"Jan 2, 3pm"` 与 `"Jan 2, 3:04pm"`，`time.ParseInLocation` 后补年份：取 fetchedAt 所在年，若结果早于 fetchedAt−24h 则 +1 年。Claude `result` 读取自 JSON 的 `result` 字段，`is_error==true` 视为错误。
- [ ] **Step 4: 运行确认通过** → PASS；检查点 `CGO_ENABLED=0 go test ./...`。

---

### Task 3: Runner

**Files:**
- Create: `internal/runner/runner.go`
- Test: `internal/runner/runner_test.go`（用 `t.TempDir()` 写假的可执行 shell 脚本）

**Interfaces:**
- Consumes: `provider.Provider`、`paths.WorkDir`
- Produces:
```go
type Kind string // "not_found" | "timeout" | "exit" | "parse" | "not_logged_in" | "empty"
type Error struct { Kind Kind; Msg string }
func (e *Error) Error() string
type Runner struct {
    BinaryOverrides map[string]string // providerID → 绝对路径（来自设置）
    Timeout         time.Duration     // 默认 60s
    LookPath        func(string) (string, error) // 可注入，默认 exec.LookPath
}
func (r *Runner) ResolveBinary(p provider.Provider) (string, error)
func (r *Runner) Fetch(ctx context.Context, p provider.Provider, dir string, now time.Time) (model.ParseResult, error) // error 为 *Error
```

- [ ] **Step 1: 写失败测试**：`TestResolveBinaryOverride`（覆盖路径优先）、`TestResolveBinaryFallbacks`（LookPath 失败时找到 `$HOME/.local/bin/<name>`）、`TestResolveBinaryNotFound`（Kind `not_found`，Msg 含"请在设置中指定"）、`TestFetchPassesEnvAndWorkdir`（假脚本输出 `$CLAUDE_CONFIG_DIR` 与 `pwd` 到文件，断言值）、`TestRunTimeoutKillsProcessGroup`（脚本 `sleep 30 & wait`，Timeout 200ms → Kind `timeout`，返回耗时 < 2s）、`TestFetchNonZeroExit`（Kind `exit`，Msg 含 stderr 前 500 字）、`TestFetchParseErrorKinds`（Parse 返回 ErrNotLoggedIn → Kind `not_logged_in`；Windows 与 RawFallback 均空 → Kind `empty`）。
- [ ] **Step 2: 运行确认失败** → FAIL。
- [ ] **Step 3: 实现**：Unix 下 `SysProcAttr{Setpgid:true}`，超时后杀进程组；登录 shell 兜底 `$SHELL -lc 'command -v <name>'`（5s 超时，仅非 Windows）。`WorkDir` 不存在时创建。
- [ ] **Step 4: 运行确认通过** → PASS；检查点。

---

### Task 4: 实例/设置存储与结果缓存

**Files:**
- Create: `internal/store/store.go`、`internal/cache/cache.go`
- Test: `internal/store/store_test.go`、`internal/cache/cache_test.go`

**Interfaces（Produces）:**
```go
// store
type Settings struct {
    IntervalMin  int               `json:"intervalMin"`  // 15；0 = 仅手动
    WarnPercent  float64           `json:"warnPercent"`  // 50
    CritPercent  float64           `json:"critPercent"`  // 80
    Binaries     map[string]string `json:"binaries"`     // providerID → 路径
    OpenAtLogin  bool              `json:"openAtLogin"`
    KeepInTray   bool              `json:"keepInTray"`   // true
}
func Open(path string) (*Store, error) // 合并默认实例（目录存在时）
func (s *Store) Instances() []model.Instance
func (s *Store) Add(providerID, dir, name string) (model.Instance, error)
func (s *Store) Update(id string, fn func(*model.Instance)) error // 重命名/停用/改间隔
func (s *Store) Remove(id string) error // 默认实例 → 错误 "默认位置的实例不能删除，可停用"
func (s *Store) Settings() Settings
func (s *Store) SaveSettings(Settings) error // IntervalMin 不在 {0,5,10,15,30,60,120} → 错误
func EffectiveInterval(inst model.Instance, set Settings) time.Duration // 0 = 仅手动
// cache
type Entry struct {
    InstanceID  string              `json:"instanceId"`
    Account     model.Account       `json:"account"`
    Windows     []model.QuotaWindow `json:"windows"`
    RawFallback string              `json:"rawFallback"`
    FetchedAt   *time.Time          `json:"fetchedAt"`
    LastError   *runner.Error       `json:"lastError"`
    LastErrorAt *time.Time          `json:"lastErrorAt"`
}
func Load(id string) (Entry, error) // 不存在 → 零值
func Save(e Entry) error            // 原子写
func ApplySuccess(e Entry, acc model.Account, r model.ParseResult, at time.Time) Entry // 清除 LastError
func ApplyFailure(e Entry, err *runner.Error, at time.Time) Entry                    // 保留 Windows
```

- [ ] **Step 1: 写失败测试**：`TestOpenCreatesDefaults`、`TestAddValidates`、`TestAddRejectsSymlinkDuplicate`、`TestRemoveDefaultFails`、`TestUpdateDisableAndInterval`、`TestPersistRoundTrip`、`TestDefaultSettings`（15/50/80/KeepInTray true）、`TestSaveSettingsRejectsBadInterval`、`TestEffectiveInterval`（实例 -1 跟随全局；实例 30 覆盖；全局 0 + 实例 -1 → 0）、`TestCacheFailureKeepsWindows`、`TestCacheSuccessClearsError`、`TestCacheRoundTrip`。
- [ ] **Step 2: 运行确认失败** → FAIL。
- [ ] **Step 3: 实现**（原子写：同目录临时文件 + rename）。
- [ ] **Step 4: 运行确认通过** → PASS；检查点。

---

### Task 5: 调度器

**Files:**
- Create: `internal/scheduler/scheduler.go`
- Test: `internal/scheduler/scheduler_test.go`

**Interfaces:**
- Consumes: store、runner、cache、provider
- Produces:
```go
type Fetcher func(ctx context.Context, inst model.Instance) // 由 mygo 层注入：Fetch + ReadAccount + cache.Apply* + Save
type Scheduler struct { /* … */ }
func New(fetch Fetcher, concurrency int, now func() time.Time) *Scheduler
func (s *Scheduler) SetInstances(insts []model.Instance, intervals map[string]time.Duration) // 实例或设置变化时调用
func (s *Scheduler) RefreshNow(ids ...string) // 空 = 全部启用实例
func (s *Scheduler) Running() map[string]bool
func (s *Scheduler) Start(ctx context.Context) // 启动即全部刷新一次，然后每 30s tick 检查到期实例
func (s *Scheduler) OnChange(fn func())        // 运行状态变化（开始/结束）时回调
```
- 到期判定：`lastAttempt + interval <= now` 且 interval > 0 且实例未停用且不在运行中。`lastAttempt` 无论成败都更新（失败不快速重试）。

- [ ] **Step 1: 写失败测试**（注入假时钟与假 Fetcher）：`TestStartRefreshesAllOnce`、`TestIntervalDue`、`TestManualOnlyNeverAuto`、`TestDisabledSkipped`、`TestNoDuplicateConcurrentRefresh`（同一实例 RefreshNow 两次只运行一次）、`TestConcurrencyLimit`（5 个实例并发峰值 ≤ 2）、`TestSchedulerTimeoutDoesNotBlockOthers`（一个 Fetcher 阻塞到 ctx 取消，其余照常完成）、`TestFailureNoFastRetry`。
- [ ] **Step 2: 运行确认失败** → FAIL。
- [ ] **Step 3: 实现**（信号量 channel 控制并发；每个 Fetch 使用带 Timeout 的 ctx）。
- [ ] **Step 4: `CGO_ENABLED=0 go test -race ./internal/scheduler/`** → PASS；检查点。

---

### Task 6: 看板聚合

**Files:**
- Create: `internal/board/board.go`
- Test: `internal/board/board_test.go`

**Interfaces（Produces，JSON camelCase）:**
```go
type WindowView struct { Key, Label, Hint, Level string; UsedPercent float64; ResetsAt *time.Time; Estimated bool }
type GroupView  struct { Name string; Windows []WindowView }
type SourceView struct { InstanceID, Name, Dir string }
type Card struct {
    Key, Title, Plan string
    FetchedAt *time.Time; Stale, Refreshing bool
    Error string; ErrorKind string
    RawFallback string
    Groups []GroupView; Sources []SourceView
}
type Section struct { ProviderID, ProviderName string; Cards []Card }
type Board struct { Sections []Section; GeneratedAt time.Time }
type Input struct { Instance model.Instance; Entry cache.Entry; Interval time.Duration; Refreshing bool }
func Build(in []Input, set store.Settings, now time.Time) Board
type TrayLine struct { Text, Level string } // "Claude · bob@x.com · 本周 · 全部模型 94%"
func Tightest(b Board) []TrayLine
```
- 规则：停用实例不出现；同 provider 同 `Account.Key`（非空）合并，取 FetchedAt 最新的 Entry 作为卡片数据，Sources 列出全部；Key 空则单独成卡（Title = 实例名）；`Refreshing` 任一来源在刷新即为 true；Error 取被选中 Entry 的 LastError（仅当 LastErrorAt 晚于 FetchedAt）；过了 ResetsAt 的窗口 UsedPercent=0、Estimated=true；Level 按阈值；Stale 按 Global Constraints；组顺序按窗口 Order；Section 按 `provider.All()` 顺序；卡片按 Title。

- [ ] **Step 1: 写失败测试**：`TestBuildMergesSameAccount`、`TestBuildSeparatesDifferentOrgs`、`TestBuildLevels`（49.9/50/80）、`TestBuildEstimatedAfterReset`、`TestBuildStale`（15 分钟间隔：44 分钟非陈旧、61 分钟陈旧；仅手动永不陈旧）、`TestBuildErrorOnlyWhenNewer`、`TestBuildSkipsDisabled`、`TestBuildNoDataCard`（无 FetchedAt 也出卡，Groups 空）、`TestTightest`。
- [ ] **Step 2–4:** 失败 → 实现 → 通过；检查点。

---

### Task 7: mygo 服务层与入口

**Files:**
- Create: `app_service.go`
- Modify: `main.go`（删除模板 Greeter/Tick）
- Generated: `src/mygo.ts`（`bun run generate`）

**Interfaces（Produces，绑定到前端）:**
```go
func (s *Service) Board() board.Board
func (s *Service) Instances() []InstanceView
func (s *Service) Providers() []ProviderInfo // {id,name}
func (s *Service) AddInstance(providerID, dir, name string) (InstanceView, error)
func (s *Service) RenameInstance(id, name string) error
func (s *Service) SetInstanceEnabled(id string, enabled bool) error
func (s *Service) SetInstanceInterval(id string, minutes int) error // -1 跟随全局
func (s *Service) RemoveInstance(id string) error
func (s *Service) Refresh(ids []string) // 空 = 全部
func (s *Service) Settings() store.Settings
func (s *Service) SaveSettings(set store.Settings) error // 同步 Runner.BinaryOverrides、调度间隔、App.SetOpenAtLogin
type InstanceView struct {
    model.Instance
    Account model.Account; EffectiveIntervalMin int
    FetchedAt *time.Time; LastError string; Refreshing bool
}
var BoardChanged = mygo.NewEvent[board.Board]("boardChanged")
```
- 任何缓存/运行状态变化 → 重新 Build → `BoardChanged.Broadcast`（100ms 去抖）；另每 60s 重建一次（陈旧/重置推测变化）。
- `main.go`：`RequestSingleInstanceLock`，`OnSecondInstance` 显示窗口；`KeepInTray` 为 true 时 `OnWindowAllClosed` 不退出；窗口 `Title:"QuotaWatcher"`，默认 1000×700。

- [ ] **Step 1: 实现服务与入口**（Fetcher 实现：`ReadAccount` → `Runner.Fetch` → `cache.ApplySuccess/ApplyFailure` → `cache.Save`）。
- [ ] **Step 2: `bun run generate`**，确认 `src/mygo.ts` 含 `Service` 与 `events.boardChanged`。
- [ ] **Step 3: 验证**：`CGO_ENABLED=0 go build ./... && CGO_ENABLED=0 go test ./...`；若可用 `go tool mygo vet .` 无告警。

---

### Task 8: 前端

**Files:**
- Modify: `index.html`、`src/main.ts`、`src/style.css`
- Create: `src/board.ts`、`src/instances.ts`、`src/settings.ts`、`src/format.ts`

**Interfaces:** `format.ts`：`formatCountdown(resetsAt: string|null, now: Date): string`（`"2小时57分后"`、`"3天后"`、`"即将重置"`、`"—"`）、`formatAgo(t: string|null, now: Date): string`（`"刚刚"`、`"3 分钟前"`、`"2 天前"`、`"从未"`）。

- [ ] **Step 1: 骨架**：顶栏标题 + "全部刷新" + 三个页签（看板 / 实例管理 / 设置）。
- [ ] **Step 2: 看板**：按 spec 5.8 草图渲染；进度条为已用比例，颜色由 Level 决定（CSS 变量，适配 light/dark）；Hint 作为 `title`；Estimated 显示"（推测）"；Stale 降低不透明度并标"陈旧"；Refreshing 显示旋转图标；Error 显示于卡片底部（含"上次成功：X 前"）；RawFallback 以 `<pre>` 显示；每卡"⟳"调用 `Service.refresh([...sourceIds])`。首屏 `Service.board()`，订阅 `events.boardChanged`；每 60s 本地重绘倒计时。
- [ ] **Step 3: 实例管理**：表格 + 添加表单（提供商下拉、路径、显示名）+ 每行操作（重命名、启用/停用、间隔下拉：跟随全局/仅手动/5/10/15/30/60/120、立即刷新、删除[非默认]）。错误用 `isCallError(err)` 显示 `err.message`。
- [ ] **Step 4: 设置**：全局间隔下拉、阈值、各提供商可执行文件路径（留空=自动查找）、开机自启、关闭窗口驻留托盘。
- [ ] **Step 5: 验证**：`bun run typecheck` 通过；`bun run dev` 启动，人工确认三页可用、看板出现本机默认实例的真实数据。

---

### Task 9: 托盘与端到端验证

**Files:**
- Create: `app_tray.go`、`resources/tray.png`（由 `resources/icon.png` 缩放为 32×32）
- Modify: `main.go`

- [ ] **Step 1: 托盘**：`WhenReady` 中 `mygo.NewTray`；菜单：打开看板、立即刷新、分隔线、`Tightest` 各行（禁用项）、分隔线、退出；`OnClick` 显示窗口；每次 BoardChanged 后 `SetMenu`、`SetToolTip`（最紧张一行）。
- [ ] **Step 2: 端到端**：`bun run dev`；在实例管理中手动添加 `~/claude-profiles/.claude-pro` 与 `~/.claude-sig`（应提示与已存在实例重复，若 `CLAUDE_CONFIG_DIR` 已作为默认实例出现）；全部刷新 → 各卡片 5 秒左右出现数据；与终端手动运行 `CLAUDE_CONFIG_DIR=<dir> claude -p /usage` 的数字一致；agy 卡片与 `agy -p /quota` 一致；确认用户项目目录的 `projects/` 下没有新增会话记录。
- [ ] **Step 3: 间隔**：把某实例间隔设为 5 分钟，观察 5 分钟内自动刷新一次；设为仅手动则不自动刷新。
- [ ] **Step 4: 构建**：`bun run build` 成功，运行产物重复 Step 2 的显示检查（含从桌面启动时的可执行文件查找）。
- [ ] **Step 5: 检查点**：`CGO_ENABLED=0 go test ./...` 全绿，`bun run typecheck` 通过。
