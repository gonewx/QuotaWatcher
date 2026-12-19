# QuotaWatcher

[English](README.md) | 简体中文

集中查看 AI 编程工具**官方订阅配额**（**Antigravity CLI、Claude Code、Codex CLI**）和 **Google Colab 计算单元余额**（Colab CLI）的桌面看板，可在 macOS、Windows、Linux 上运行。

它不碰你的 token，而是像你自己在终端里输入 `/usage` 那样，定时让官方 CLI 报告用量，再把结果汇总到看板和一个置顶的小悬浮窗里。

![看板与悬浮窗](docs/images/overview.jpg)

悬浮窗：半透明、置顶，每行开头是对应工具的官方图标（Antigravity、Claude Code、Codex、Colab），鼠标悬停可看到工具名。

![悬浮窗](docs/images/widget.png)

<sub>截图使用示例数据（虚拟机中的模拟 CLI 输出）。</sub>

## 优点

- **不碰凭据，封号风险最低**：不读取任何 token 或 Cookie，不自行访问官方接口，也不修改你的 CLI 配置。网络请求由官方客户端用它自己的登录发出，和你手动查询用量没有区别。
- **0 额度消耗**：调用的都是 CLI 自带的本地用量命令，不会调用模型，不会占用 5 小时 / 每周配额。
- **多账号、多目录**：同一工具可以配置多个目录（例如多个 `CLAUDE_CONFIG_DIR`、`CODEX_HOME`），每个目录对应一个账号；同一账号出现在多个目录时会自动合并成一张卡。
- **一眼看全**：5 小时、每周等各个窗口的已用比例、颜色预警和重置时间（倒计时 / 具体时间 / 两者），Antigravity 按官方分组显示（Gemini、Claude & GPT）。
- **小巧的置顶悬浮窗**：半透明，不占任务栏，可以拖动；在看板里用 📌 选择要显示哪些窗口；每行带工具图标，不会混淆。
- **省心**：刷新间隔可以全局设置或按实例设置（也可以只手动刷新）；有托盘菜单；应用内自动更新，更新包带签名校验。
- **跨平台**：macOS（Intel / Apple 芯片通用，已签名并公证）、Windows（x64 / ARM64）、Linux（deb、rpm、AppImage、一键安装脚本）。

## 局限

- **需要本机装好并登录官方 CLI**：看哪个工具，就要先装好它的 CLI 并用订阅账号登录。仅用 API key 或第三方中转的目录，只会显示"未登录或非订阅模式"。
- **只看官方订阅**：不显示 API key 余额，也不显示第三方中转站的用量。
- **不是秒级实时**：每次刷新都要启动一次 CLI，Claude 约需 4 秒，所以默认每 15 分钟刷新一次，最短 5 分钟。没刷新时，看板显示的是上次的结果，并标注"X 分钟前"。
- **依赖 CLI 的输出格式**：Claude 的 `/usage` 输出的是给人看的文字，CLI 升级后格式可能变化。届时卡片会直接显示原文，不会报错，但要等本应用更新后才能恢复成进度条显示。
- **Antigravity、Colab 只支持一个账号**：agy 的登录状态存在系统里，Colab CLI 的登录存在系统钥匙串里，都不在配置目录里，所以只能看当前登录的那个账号。
- **会带来官方 CLI 自身的副作用**：每次查询都相当于运行了一次官方 CLI，它可能会更新自己的启动计数、日志等文件，Codex 还可能按自己的配置启动 MCP 服务。
- **GNOME（Wayland）的取舍**：GNOME 原生 Wayland 不允许应用把窗口置顶，也不允许窗口不出现在 Dock 里，所以本应用在 GNOME 下会改走 XWayland。如果你用分数缩放，字体可能发虚，可以设置 `QUOTAWATCHER_NATIVE_WAYLAND=1` 换回原生 Wayland，但此时悬浮窗需要你右键勾选"置顶"，而且会出现在 Dock 里。
- **Windows 安装包未做代码签名**：首次运行会看到 SmartScreen 提示。
- **AppImage 不能自动更新**：需要到 Releases 下载新的 AppImage 替换旧文件（应用里“检查更新”会说明并给出下载链接）。Linux 上想要自动更新，请用一键安装脚本，或用包管理器更新 deb / rpm 包。
- **Linux 依赖系统组件**：需要 GTK 3 和 WebKitGTK 4.1。deb、rpm 包会自动安装这些依赖；AppImage 不包含它们，要求系统里已经有。

## 工作原理

| 工具 | 运行的命令 |
|---|---|
| Claude Code | `claude -p /usage --output-format json --no-session-persistence --strict-mcp-config`（非默认目录时设置 `CLAUDE_CONFIG_DIR`） |
| Antigravity CLI | `agy -p /quota --output-format json` |
| Codex CLI | `codex app-server`，发送 `account/rateLimits/read` 和 `account/read` 两个请求（非默认目录时设置 `CODEX_HOME`） |
| Colab CLI | `colab usage`（计算单元余额、每小时消耗和当前分配的运行时数量；卡片按当前速率推算余额何时耗尽） |

命令都在应用专用的工作目录里运行，并关闭了会话保存，所以不会在你的项目里留下会话记录。

## 安装

从 [Releases](https://github.com/gonewx/QuotaWatcher/releases/latest) 下载：

| 系统 | 文件 |
|---|---|
| macOS（Intel / Apple 芯片通用） | `quotawatcher-<版本>.dmg` |
| Windows | `quotawatcher-setup-<版本>-amd64.exe`（ARM 设备选 `-arm64.exe`） |
| Debian / Ubuntu | `quotawatcher_<版本>_amd64.deb` |
| Fedora / openSUSE | `quotawatcher-<版本>-1.x86_64.rpm` |
| 其他 Linux | `QuotaWatcher-<版本>-x86_64.AppImage`，或用一键安装脚本 |

Linux 一键安装（装到 `~/.local`，支持自动更新）：

```sh
curl -fsSL https://github.com/gonewx/QuotaWatcher/releases/latest/download/install.sh | sh
```

- **Windows 提示"Windows 已保护你的电脑"**：点"更多信息 → 仍要运行"。

## 使用

1. 先在终端里用订阅账号登录要查看的 CLI（`claude`、`agy`、`codex`、`colab`）。
2. 打开 QuotaWatcher。以下默认位置会自动出现：`~/.claude`、`~/.gemini/antigravity-cli`、`~/.codex`、`~/.config/colab-cli`，以及启动时 `CLAUDE_CONFIG_DIR` 和 `CODEX_HOME` 指向的目录。
3. 其他配置目录在"实例管理"里手动添加。
4. 在 Linux 和 macOS 上，应用优先使用你的 shell 配置中的 `PATH`，与终端里运行的是同一份 CLI；其次才是应用自身的 `PATH` 和常见安装位置（`~/.local/bin`、mise / asdf 的 shims、volta、bun、pnpm、npm 全局、Homebrew）；如果仍提示找不到，在"设置"里填写它的可执行文件路径。

## 开发

需要 Go 1.27+ 和 [Bun](https://bun.sh)。

```sh
bun install
bun run dev            # 开发模式（热重载）
CGO_ENABLED=0 go test ./...
bun run typecheck
bun run build          # 构建当前平台
bun run build:appimage # Linux AppImage
```

虚拟机端到端测试见 `scripts/vmtest/`，发布流程见 [docs/RELEASING.md](docs/RELEASING.md)。

## 许可证

[MIT](LICENSE)

工具图标取自 [LobeHub Icons](https://github.com/lobehub/lobe-icons)（MIT）。产品名称与标志归各自所有者所有。
