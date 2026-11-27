import { defineConfig } from "mygo-cli";
import pkg from "./package.json" with { type: "json" };

// mygo CLI 用 Bun 求值本文件；仅声明用到的 process.env，避免引入 @types/node
declare const process: { env: Record<string, string | undefined> };

// macOS 签名与公证：CI 中由 release 工作流从 Secrets 注入；未设置时为 ad hoc 签名（未签名版）。
//   MACOS_SIGNING_IDENTITY  例如 "Developer ID Application: Your Name (TEAMID)"
//   NOTARY_KEYCHAIN         工作流导入凭据的钥匙串（本机构建时可不设，使用登录钥匙串）
const signingIdentity = process.env.MACOS_SIGNING_IDENTITY || undefined;

export default defineConfig({
  name: "QuotaWatcher",
  // 发布后不要再改：数据目录、单实例锁、窗口状态都以它区分
  identifier: "com.gonewx.quotawatcher",
  // Windows "应用和功能"中的发布者、文件属性中的公司；macOS Info.plist 中的版权
  publisher: "gonewx",
  copyright: "© 2026 gonewx",
  // 版本只在 package.json 维护；release 工作流核对标签 v<version> 与之一致
  version: pkg.version,
  // `mygo dev` runs devCommand and loads devUrl; `mygo build` runs
  // buildCommand and embeds frontendDist into the app.
  devUrl: "http://localhost:5173",
  devCommand: "bun run dev:web",
  buildCommand: "bun run build:web",
  frontendDist: "dist",
  bindings: "src/mygo.ts",
  out: "build",
  // 应用内自动更新：从 GitHub Releases 的最新版本读取更新清单，用公钥验签。
  // 私钥不入库：本机 ~/.config/mygo/update-keys/quotawatcher/mygo-update.key，
  // CI 中为 Secret MYGO_UPDATER_PRIVATE_KEY。
  updates: {
    publicKey: "9YS7q1zPrxvgtVJ5/zLhrLVz3Q+/R1PIZDc1lSWkejs=",
    github: "gonewx/QuotaWatcher",
  },
  macos: signingIdentity
    ? {
        signingIdentity,
        notarize: { keychainProfile: "notary", keychain: process.env.NOTARY_KEYCHAIN },
      }
    : {},
  linux: { formats: ["deb", "rpm"] },
});
