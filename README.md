# QuotaWatcher

English | [简体中文](README.zh-CN.md)

A desktop dashboard for the **official subscription quotas** of AI coding tools (**Antigravity CLI, Claude Code and Codex CLI**) and the **compute-unit balance of Google Colab** (Colab CLI). Runs on macOS, Windows and Linux.

It never touches your tokens. Like typing `/usage` in a terminal yourself, it periodically asks each official CLI to report its usage, then shows the results on a dashboard and in a small always-on-top widget.

![Dashboard and widget](docs/images/overview.jpg)

The widget: translucent and always on top. Each row starts with the official icon of its tool (Antigravity, Claude Code, Codex, Colab); hover it for the tool name.

![Widget](docs/images/widget.png)

<sub>Screenshots use sample data (simulated CLI output in a VM).</sub>

## Strengths

- **Never touches credentials, lowest ban risk**: it reads no tokens or cookies, never calls official APIs itself and never edits your CLI configuration. Network requests are made by the official client with its own login, exactly as when you check usage by hand.
- **Zero quota cost**: it only runs each CLI's built-in, local usage command. No model is called, so your 5-hour and weekly quotas are untouched.
- **Multiple accounts and directories**: configure several directories per tool (e.g. multiple `CLAUDE_CONFIG_DIR` or `CODEX_HOME`), one account each; an account found in several directories is merged into one card.
- **Everything at a glance**: used percentage of every window (5-hour, weekly, …), color warnings and reset time (countdown / exact time / both). Antigravity is shown by its official groups (Gemini, Claude & GPT).
- **Small always-on-top widget**: translucent, out of the taskbar, draggable; pick what it shows with 📌 on the dashboard; each row carries a tool icon, so accounts never get mixed up.
- **Low maintenance**: refresh interval set globally or per instance (or manual only); tray menu; in-app auto-update with signed update packages.
- **Cross-platform**: macOS (universal, Intel and Apple silicon, signed and notarized), Windows (x64 / ARM64), Linux (deb, rpm, AppImage, one-line install script).

## Limitations

- **The official CLIs must be installed and logged in**: to watch a tool, install its CLI and log in with your subscription. Directories that use an API key or a third-party relay show "not logged in or not a subscription".
- **Official subscriptions only**: no API key balances, no third-party relay usage.
- **Not real-time to the second**: each refresh launches the CLI (about 4 seconds for Claude), so the default interval is 15 minutes and the shortest is 5. Between refreshes the dashboard shows the last result with "N minutes ago".
- **Depends on CLI output**: Claude's `/usage` prints human-readable text, which may change when the CLI is updated. The card then shows the raw text instead of failing, and the progress bars come back once this app is updated.
- **One Antigravity / Colab account only**: agy keeps its login in the system and Colab CLI in the system keyring, not in the config directory, so only the currently logged-in account can be shown.
- **Side effects of the official CLIs**: every check is a real run of the official CLI, which may update its own launch counters and logs; Codex may also start MCP servers from its own configuration.
- **A trade-off on GNOME (Wayland)**: native GNOME Wayland lets no app keep a window on top or out of the Dock, so on GNOME this app runs through XWayland. With fractional scaling text may look soft; set `QUOTAWATCHER_NATIVE_WAYLAND=1` to go back to native Wayland, where you pin the widget yourself (right-click → "Always on Top") and it shows in the Dock.
- **Windows installer is not code-signed**: the first run shows a SmartScreen prompt.
- **The AppImage does not update itself**: download the new AppImage from Releases and replace the old file (the app's "Check for updates" says so and links there). For auto-update on Linux, use the install script, or the deb / rpm packages through your package manager.
- **Linux needs system libraries**: GTK 3 and WebKitGTK 4.1. The deb and rpm packages pull them in; the AppImage does not bundle them.

## How it works

| Tool | Command it runs |
|---|---|
| Claude Code | `claude -p /usage --output-format json --no-session-persistence --strict-mcp-config` (with `CLAUDE_CONFIG_DIR` for non-default directories) |
| Antigravity CLI | `agy -p /quota --output-format json` |
| Codex CLI | `codex app-server`, sending `account/rateLimits/read` and `account/read` (with `CODEX_HOME` for non-default directories) |
| Colab CLI | `colab usage` (compute-unit balance, hourly usage rate and number of assigned runtimes; the card estimates when the balance runs out at the current rate) |

Commands run in a working directory of the app's own with session saving off, so they leave no session history in your projects.

## Install

Download from [Releases](https://github.com/gonewx/QuotaWatcher/releases/latest):

| System | File |
|---|---|
| macOS (universal) | `quotawatcher-<version>.dmg` |
| Windows | `quotawatcher-setup-<version>-amd64.exe` (`-arm64.exe` for ARM devices) |
| Debian / Ubuntu | `quotawatcher_<version>_amd64.deb` |
| Fedora / openSUSE | `quotawatcher-<version>-1.x86_64.rpm` |
| Other Linux | `QuotaWatcher-<version>-x86_64.AppImage`, or the install script |

One-line install on Linux (into `~/.local`, with auto-update):

```sh
curl -fsSL https://github.com/gonewx/QuotaWatcher/releases/latest/download/install.sh | sh
```

- **Windows says "Windows protected your PC"**: click "More info → Run anyway".

## Usage

1. Log in to the CLIs you want to watch (`claude`, `agy`, `codex`, `colab`) with your subscription account in a terminal.
2. Open QuotaWatcher. These default locations show up by themselves: `~/.claude`, `~/.gemini/antigravity-cli`, `~/.codex`, `~/.config/colab-cli`, and the directories that `CLAUDE_CONFIG_DIR` and `CODEX_HOME` point to when the app starts.
3. Add other config directories under "Instances" (实例管理).
4. On Linux and macOS the app first uses the `PATH` from your shell configuration, so it runs the same CLI as your terminal. It then falls back to its own `PATH` and common install locations (`~/.local/bin`, mise / asdf shims, volta, bun, pnpm, npm global, Homebrew). If it still says it cannot find one, set its path under "Settings" (设置).

The interface is currently in Chinese.

## Development

Requires Go 1.27+ and [Bun](https://bun.sh).

```sh
bun install
bun run dev            # development mode with hot reload
CGO_ENABLED=0 go test ./...
bun run typecheck
bun run build          # build for this platform
bun run build:appimage # Linux AppImage
```

VM end-to-end tests live in `scripts/vmtest/`; the release process is in [docs/RELEASING.md](docs/RELEASING.md).

## License

[MIT](LICENSE)

Tool icons come from [LobeHub Icons](https://github.com/lobehub/lobe-icons) (MIT). Product names and logos are trademarks of their respective owners.
