# 发布流程

发布由 GitHub Actions 完成（`.github/workflows/release.yml`）：推送 `v<版本>` 标签后，各平台并行构建并上传到一个 **Release 草稿**，你检查后点发布；发布后已安装的应用会通过自动更新收到新版本。

## 发布一个新版本

1. 修改 `package.json` 的 `version`（这是唯一的版本来源）。
2. 在 `CHANGELOG.md` 顶部加上该版本的说明，标题为 `## <版本>`。它会显示在应用的更新窗口里；缺少这一节工作流会直接失败。
3. 提交并推送标签：
   ```sh
   git commit -am "release: v0.2.0"
   git tag v0.2.0
   git push origin main v0.2.0
   ```
4. 在 [Actions](https://github.com/gonewx/QuotaWatcher/actions) 中等待 Release 工作流完成（约 10–20 分钟；macOS 公证会多几分钟）。
5. 打开 [Releases](https://github.com/gonewx/QuotaWatcher/releases) 中的草稿，确认文件齐全后点 **Publish release**。

预发布版本用带连字符的标签，如 `v0.2.0-beta.1`：工作流会把它标为 Pre-release，只有在更新窗口中选择接收预发布版本的用户才会更新。

## 产物

| 平台 | 文件 |
|---|---|
| macOS | `quotawatcher-<版本>.dmg`（universal），自动更新包与清单 |
| Windows | `quotawatcher-setup-<版本>-amd64.exe` / `-arm64.exe`、`install.ps1`，自动更新包与清单 |
| Linux | `.deb`、`.rpm`（amd64 / arm64）、`tar.gz`、`install.sh`、AppImage（amd64），自动更新包与清单 |

## Secrets

在仓库 Settings → Secrets and variables → Actions 中配置（或用 `gh secret set`）。

| Secret | 必需 | 说明 |
|---|---|---|
| `MYGO_UPDATER_PRIVATE_KEY` | 是 | 自动更新签名私钥，本机位于 `~/.config/mygo/update-keys/quotawatcher/mygo-update.key` |
| `MACOS_CERTIFICATE` | 否 | Developer ID Application 证书（含私钥）导出的 `.p12`，base64 编码 |
| `MACOS_CERTIFICATE_PASSWORD` | 否 | 导出 `.p12` 时设置的密码 |
| `MACOS_SIGNING_IDENTITY` | 否 | 证书名称，如 `Developer ID Application: Your Name (TEAMID)` |
| `APPLE_ID` | 否 | 开发者账号的 Apple ID |
| `APPLE_TEAM_ID` | 否 | 团队 ID（证书名称括号里的 10 位代码） |
| `APPLE_APP_PASSWORD` | 否 | Apple ID 的 App 专用密码，在 [account.apple.com](https://account.apple.com) → 登录与安全性 中创建 |

**更新签名私钥务必备份**（如存入密码管理器）。已安装的应用只接受用它签名的更新：私钥丢失，这些应用就再也收不到更新；私钥泄露，别人就能向你的用户推送程序。

### 配置 macOS 签名与公证

未配置时 macOS 版是未签名构建，用户首次打开需在"系统设置 → 隐私与安全性"中点"仍要打开"。配置步骤：

1. 在 Mac 的"钥匙串访问"中找到 **Developer ID Application** 证书，连同私钥导出为 `.p12` 并设置密码。（没有该证书时，在 [developer.apple.com](https://developer.apple.com/account/resources/certificates) 创建，类型选 Developer ID Application。）
2. 设置 Secrets（在仓库目录下执行，命令会提示输入值，不会出现在命令历史里）：
   ```sh
   base64 -i DeveloperID.p12 | gh secret set MACOS_CERTIFICATE
   gh secret set MACOS_CERTIFICATE_PASSWORD
   gh secret set MACOS_SIGNING_IDENTITY   # Developer ID Application: Your Name (TEAMID)
   gh secret set APPLE_ID
   gh secret set APPLE_TEAM_ID
   gh secret set APPLE_APP_PASSWORD
   ```
3. 之后的发布会自动签名并公证 macOS 应用与 dmg。

Windows 安装包目前未签名，可以正常安装；用户首次运行会看到 SmartScreen 提示，点"更多信息 → 仍要运行"。

## 发布前的本地检查（可选）

```sh
CGO_ENABLED=0 go test ./...
bun run typecheck
scripts/vmtest/windows-e2e.sh      # 需 Windows 虚拟机已开机
scripts/vmtest/macos-e2e.sh        # 需 macOS 虚拟机已开机
```
