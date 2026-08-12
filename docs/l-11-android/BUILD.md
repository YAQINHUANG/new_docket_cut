# L-11 Android 原生壳构建指南 (v1.6 / V49)

**修订历史:**

- V1 (2026-07-08): 初始 Android 原生壳构建与 TLS 配置指南。
- V2 (2026-08-05): 同步 V47 Capacitor 依赖、HTTPS-only 安全基线与 5554 受控链路边界；主/release 仅信任系统 CA，debug 临时 user CA 不得用于生产。
- V3 (2026-08-05): 同步 V49 bootstrap 入口；由脚本生成/修复 ignored Android 工程、写入 main/debug 安全模板并归一化 Manifest，避免手工配置漂移。
- V4 (2026-08-05): 增加生产 CA 与目标主机的成对参数注入；无参数保持 system-only，遗留 CA fail-closed，明确生产 CA 不入库。
- V5 (2026-08-11): 补充 unsafe request Origin gate 配置语义，并区分 401 鉴权失败与 403 来源拒绝。

## 概述

本指南说明如何使用 Capacitor 将现有 PWA 前端打包为 Android APK，用于 L-11 手机原生 App MVP。

通过 Capacitor WebView 壳技术，前端 `web/dist` 产物被嵌入到原生 Android 工程中，配合 Tailscale 内网穿透实现 HTTPS 访问 NAS 后端，最终在 L-11 手机上以原生 App 形态运行（含离线缓存、触觉反馈、相册选视频等能力）。

## 前置环境要求

- **JDK 21+**：当前 Capacitor 8 / Android 工程构建要求，当前开发机 Java 8 不兼容
- **Android Studio Hedgehog (2023.1.1) 或更新版本**
- **Android SDK 34**：targetSdk 跟随 Capacitor 模板默认值
- **Gradle 8.x**：Capacitor 7+ 要求，Android Studio 自带，无需单独安装
- **Node.js 20+**：与 Dockerfile 一致，用于构建前端
- **Tailscale 账号**：用于 HTTPS 访问 NAS 后端

## 构建步骤

> 所有命令在项目根目录 `e:\Qin\ai\new_docket_cut` 执行，**非 `web/` 子目录**。

1. 构建前端：`cd web && npm run build && cd ..`
2. 运行工程 bootstrap：`pwsh -NoProfile -File scripts/bootstrap-android-v539.ps1`（缺少 ignored `android/` 时自动执行 `cap add android`，复制 main/debug 安全模板，归一化 Manifest 并执行 `cap sync android`）
3. 打开 Android Studio：`npx cap open android`
4. Android Studio: Build → Build APK(s) → 生成 `app-debug.apk`
5. 产物路径：`android/app/build/outputs/apk/debug/app-debug.apk`

> `android/` 默认被 Git 忽略，干净 checkout 不要依赖本机残留目录；每次重新生成或切换依赖后先运行 bootstrap。脚本的 `-SkipSync` 仅用于需要单独检查模板/Manifest 的场景。

## TLS CA 信任配置（Tailscale HTTPS 必需）

由于 NAS 后端通过 Tailscale 自签 CA 提供 HTTPS 服务，Android WebView 默认不信任该 CA，需手动配置信任链。

1. 在 Tailscale/fnOS 管理侧导出真实 CA 证书（Base64 PEM 格式），保存到工作区之外的临时路径；不得提交到仓库。
2. 使用真实后端主机名或 IPv4 地址运行成对参数：`pwsh -NoProfile -File scripts/bootstrap-android-v539.ps1 -ProductionCaPath "D:\secrets\fnos-ca.pem" -ProductionHost "nas.example.ts.net"`。脚本会将 CA 复制为 ignored 的 `android/app/src/main/res/raw/production_ca.pem`，按主机生成 `network_security_config.main.xml`，并输出 `android_bootstrap_production_ca=CONFIGURED`。
3. 未提供两个参数时脚本保持 system-only 主配置并输出 `android_bootstrap_production_ca=NOT_PROVIDED`；若发现遗留 `production_ca.pem` 会直接失败，必须显式提供新的 CA 与主机，避免误打包旧证书。只提供一个参数同样失败；CA 文件必须是单个有效 X.509 PEM，不能携带私钥。
4. `docs/l-11-android/network_security_config.main.xml` 只包含系统 CA；配置生产 CA 时使用 `network_security_config.production.xml` 的 host-scoped 模板，不能把 debug 模板或用户 CA 带入 release；`network_security_config.debug.xml` 的 user CA 仅用于 5554 受控自签证书测试。
5. 生产可信 HTTPS/CA、release 签名和实体设备验收仍需在真实环境完成；本机 bootstrap/5554 证据不能替代这些外环门禁。

## 后端跨域配置（config.yaml）

原生壳从 `https://localhost` 加载，后端 API 在 `https://nas.tail-xxxx.ts.net:8080`，属跨域。需在 `config.yaml` 配置：

```yaml
server:
  cors_allowed_origins: ["https://localhost"]
auth:
  cookie_samesite: "none"
```

说明：

- `cors_allowed_origins` 必须包含 `https://localhost`（Capacitor 原生壳的 origin）；该列表同时控制 CORS 回显和 unsafe request 服务端放行
- PWA 经过反向代理时应保留原始 `Host`；若代理会改写 `Host`，必须把外部 PWA Origin 明确加入 `cors_allowed_origins`
- `cookie_samesite: "none"` 允许跨站 cookie，`Secure` 属性由后端自动派生（sameSite=none 时强制 Secure=true，无需单独配置，要求后端 HTTPS）
- 非白名单 Origin 的 POST/PUT/PATCH/DELETE 等请求会在业务 handler 前返回 403，即使请求携带合法 session cookie 也不会执行副作用
- 默认 PWA 同源场景下无需此配置，仅原生壳访问时启用
- 主/release `usesCleartextTraffic=false` 且只信任系统 CA；5554 受控脚本使用的 debug user CA overlay 仅用于临时自签证书，不能替代生产可信证书链。

## 真机验证步骤

1. 手机开启 USB 调试，连接电脑
2. Android Studio 中 Run 或 `adb install app-debug.apk`
3. 启动 App → 在设置面板配置后端地址（`https://nas.tail-xxxx.ts.net:8080`）
4. 登录 → 编辑时间线 → 导出
5. 验证 SW 离线缓存（飞行模式加载界面）
6. 验证触觉反馈（磁吸/长按时）
7. 验证相册选视频上传

## 常见问题

- **Java 版本不符**：升级 JDK 21+，设置 `JAVA_HOME`
- **Capacitor sync 失败**：检查 `web/dist` 是否存在（先 `npm run build`）
- **WebView 白屏**：检查 `AndroidManifest.xml` 网络权限 + `network_security_config.xml` 配置
- **TLS 握手失败**：确认使用真实 `-ProductionCaPath`/`-ProductionHost` 成对参数重新 bootstrap，且输出 `android_bootstrap_production_ca=CONFIGURED`
- **Gradle 版本冲突**：使用 Android Studio 自带 Gradle 8.x，勿手动降级
- **跨域 401**：确认 `config.yaml` `cors_allowed_origins` 包含 `https://localhost` + `cookie_samesite=none`
- **跨域 403**：确认请求 Origin 与 `cors_allowed_origins` 精确匹配；不要用通配符，也不要通过关闭 Origin gate 绕过

## 迭代流程（前端代码变更后）

```bash
cd web && npm run build && cd ..
npx cap sync android
# Android Studio 中 Run / Rebuild
```
