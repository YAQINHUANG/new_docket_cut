# L-11 手机原生 App 设计文档

- 创建日期：2026-07-08
- 状态：代码层已完成（v1.5 前置改造 + v1.6 MVP + v1.7 状态栏沉浸式 + v2.7 韧性收口），工程层（APK 构建+真机验证）待用户执行
- 关联 spec：§10 P1+ 功能（L-11）
- 历史状态：v1.0 预留 → v1.5-v1.7 代码层实现完成（详见 §9 实现路线图）

---

## 1. 背景与目标

### 1.1 需求来源

L-11 是需求文档 §10 中唯一未实现的功能条目，原文为：

> 手机原生 App：WebView 壳（复用网页前端）或独立原生 App，复用同一后端 API（首版只做网页/PWA，App 预留）。

在 v1.0 阶段，L-11 状态明确为「v1.0 不实现，预留 v1.1+」。当前 PWA 支持已落地（manifest.json standalone + Service Worker 路由策略表），原生 App 作为 v1.1+ 的增量能力预留。

### 1.2 当前 PWA 已满足的使用场景

现有 PWA 实现已覆盖以下场景：

- 通过手机浏览器（华为鸿蒙 4.0 Android 兼容浏览器）访问 NAS 后端
- 「添加到主屏幕」后以 standalone 模式启动，隐藏浏览器地址栏（manifest.json `display: "standalone"`，`orientation: "portrait"`）
- Service Worker 提供离线静态资源缓存（带哈希文件名 CacheFirst + index.html NetworkFirst + LRU 上限 100 条目）
- 断网只读守卫：`OfflineBanner` 在 `online=false` 时顶部显示「网络已断开 · 只读模式」红条
- 状态栏适配：index.html 已配置 `viewport-fit=cover`，theme-color `#0a0a0a` 与暗色主题一致
- 触觉反馈：Timeline 磁吸命中与长按拖动已调用 `navigator.vibrate(10)`（在不支持 vibrate 的设备上 `try/catch` 静默忽略；navigator.vibrate 在部分 Android WebView 中可用但行为不一致，PWA 场景下降级为无触觉，不影响功能）

### 1.3 原生 App 的增量价值

PWA 受浏览器沙箱限制，以下场景原生 App 可提供增量价值：

- **离线编辑**：PWA 仍需后端 API 在线才能编辑（时间线数据来自 SQLite + Go API）。原生壳本身加载 Web 资源可完全离线（从 APK 本地读取），但编辑/导出仍依赖网络访问 NAS 后端。
- **原生文件选择器**：`<input type="file">` 在浏览器中受限于系统文件选择器，无法直接访问相册视频流。原生 Camera/Filesystem 插件可调用系统相册/相机，提升 L-12 手机本地上传体验。
- **触觉反馈**：`navigator.vibrate` 在部分 Android 浏览器（含鸿蒙）行为不一致或被禁用。Capacitor Haptics 通过原生 Vibrator 服务提供稳定反馈。
- **推送通知**：导出完成通知（长视频导出耗时数分钟，原生推送可让用户切后台等待）。
- **沉浸式状态栏/导航栏**：原生壳可精确控制状态栏颜色与安全区，比浏览器 meta theme-color 更可靠。
- **应用商店分发**：APK 可通过应用市场或企业内测分发，比 PWA「添加到主屏幕」更适合非技术用户。

---

## 2. 技术选型对比

### 2.1 候选方案

| 方案 | 描述 |
|---|---|
| **A: Capacitor WebView 壳** | 复用现有 PWA 前端（React/Vite 产物），通过 Capacitor 桥接原生能力（Haptics/Filesystem/Camera 等） |
| **B: React Native 独立原生** | 用 React Native 重写 UI，独立组件渲染（非 WebView），通过 fetch 调用同一后端 API |
| **C: 纯 WebView** | Android WebView + JS Bridge，自行实现原生桥接与打包脚本 |

### 2.2 对比维度

| 维度 | A: Capacitor | B: React Native | C: 纯 WebView |
|---|---|---|---|
| 开发成本 | 低 | 高（重写全部 UI 组件） | 中（需自实现桥接与打包） |
| 前端复用率 | 高复用（直接打包 web/dist，MVP 阶段无需改 UI，原生增强阶段少量适配） | 0%（重写） | 高复用（加载 web/dist，需自实现桥接） |
| 性能 | WebView 渲染（与 PWA 一致） | 原生组件渲染（更流畅） | WebView 渲染 |
| 原生能力 | 插件生态丰富（官方 + 社区） | 需 RN 原生模块或社区库 | 需自实现 JS Bridge |
| 维护成本 | 低（跟随 Web 前端升级） | 高（双前端代码库同步） | 中（自维护桥接） |
| 社区生态 | Ionic 官方维护，活跃 | Meta 维护，生态最大 | 无统一生态，自行造轮子 |
| iOS 支持 | 同一套代码可生成 iOS | 同上 | 需重写 iOS WKWebView 部分 |
| 离线打包 | web/dist 嵌入 APK | JS Bundle 嵌入 | web/dist 嵌入 |

### 2.3 推荐方案

**推荐方案 A：Capacitor WebView 壳**。

理由：

1. **复用率最高**：现有 PWA 前端（≥310 测试 + tsc + build 全绿）高复用，MVP 阶段无需修改 UI 组件，原生增强阶段需少量适配（Timeline.tsx 触觉、SourceBrowser.tsx 文件选择器），避免引入新 bug 面。
2. **开发成本最低**：仅需添加 Capacitor 配置 + 少量原生增强代码，1-2 个切片可完成最小可用版本。
3. **原生能力按需引入**：Haptics/Filesystem/Camera 通过官方插件按需安装，不污染现有前端代码（通过运行时 `Capacitor.isNativePlatform()` 判断）。
4. **与 PWA 一致性**：Web 资源就是 `web/dist` 产物，SW 缓存策略仍然生效，离线行为与浏览器 PWA 完全一致。
5. **维护成本低**：前端迭代只需重新 `npm run build` + `npx cap sync`，无需双前端同步。
6. **iOS 平滑过渡**：后续若需 iOS，`npx cap add ios` 即可生成 Xcode 工程，同一套 Web 资源。

方案 B（React Native）的主要劣势是重写成本高且引入双前端代码库维护负担，与「复用同一后端 API」的设计原则冲突（虽然 API 复用，但 UI 不复用）。方案 C（纯 WebView）需自行实现桥接与打包，重复造 Capacitor 已解决的轮子，无社区生态支持。

---

## 3. 架构设计

### 3.1 总体架构

```
+---------------------------------------------------+
|  手机端（华为鸿蒙 4.0 / Android）                 |
|  +---------------------------------------------+  |
|  | Capacitor Android 壳（APK）                 |  |
|  |  +---------------------------------------+  |  |
|  |  | Web 层（web/dist 内嵌静态资源）       |  |  |
|  |  |  - React + Vite 产物（现有前端）      |  |  |
|  |  |  - Service Worker（离线缓存策略）     |  |  |
|  |  |  - manifest.json（standalone 配置）   |  |  |
|  |  +-----------+---------------------------+  |  |
|  |              | Capacitor Bridge (JS↔Native)|  |
|  |  +-----------v---------------------------+  |  |
|  |  | Native 层（Android）                  |  |  |
|  |  |  - Haptics（Vibrator 服务）           |  |  |
|  |  |  - Filesystem（本地存储）             |  |  |
|  |  |  - Camera（相册/相机 Intent）         |  |  |
|  |  |  - App（生命周期管理）                |  |  |
|  |  +---------------------------------------+  |  |
|  +---------------------------------------------+  |
+------------------------+--------------------------+
                         | HTTPS / Tailscale WireGuard
                         v
+---------------------------------------------------+
|  NAS（飞牛 OS）                                    |
|  +---------------------------------------------+  |
|  | 后端 Go (Gin) + SQLite + FFmpeg             |  |
|  |  - REST API（/api/* 现有路由）              |  |
|  |  - WebSocket（/ws/progress 状态推送）       |  |
|  |  - 静态文件（/files/* 含 /files/export/*）  |  |
|  |  - 健康检查（/health 未鉴权）               |  |
|  +---------------------------------------------+  |
+---------------------------------------------------+
```

### 3.2 复用同一后端 API

原生 App 复用现有 Go (Gin) + SQLite + FFmpeg 后端的全部业务逻辑，但需新增跨域支持（见下方说明与 §3.5）：

- REST API：`/api/*` 现有路由（项目/片段/AI/导出等，含 `/api/storage` 鉴权存储查询、`/api/exports/*` 导出元数据管理）
- WebSocket：`/ws/progress` 状态推送（导出进度、AI 建议流式返回）
- 静态文件：`/files/*`（源视频流式播放，导出产物通过 `/files/export/*` 提供）
- 健康检查：`/health`（未鉴权，供 App 探测后端可达性）
- 鉴权：现有 session/cookie 鉴权（`internal/auth`），跨域场景需调整 cookie 策略（见 §3.5）

> 跨域说明：Capacitor 原生壳从 `https://localhost` 加载 Web 资源，后端 API 在 `https://nas.tail-xxxx.ts.net:8080`，属于跨域请求。**v1.5 已完成后端 CORS 中间件**（`internal/api/api.go` 的 `CORSMiddleware`，通过 `config.yaml` 的 `server.cors_allowed_origins` 配置，空=关闭 CORS 保持 PWA 同源行为，非空=严格白名单匹配 + OPTIONS 预检短路 204 绕过鉴权 + Vary: Origin 防缓存串域）。原生 App 需在 `config.yaml` 配置 `cors_allowed_origins: ["https://localhost"]` 启用 CORS。Capacitor Server 插件代理方案为备选（使 WebView 与后端同源，无需 CORS）。
>
> **v1.5 完成状态**：CORS 中间件已实现（切片50），含 11 单元测试 + 1 集成测试（OPTIONS 预检绕过 requireAuth）。

### 3.3 后端地址配置

原生 App 支持两种后端地址模式，二者互斥（见 §6.1 配置说明）：

- **Tailscale 域名模式（推荐）**：如 `https://nas.tail-xxxx.ts.net:8080`（外网通过 Tailscale 访问），配合 `androidScheme: "https"` + `allowMixedContent: false`
- **局域网 IP 模式（仅开发调试）**：如 `http://192.168.1.100:8080`（家庭/办公局域网直连），需 `androidScheme: "http"` + `allowMixedContent: true`；HTTPS 页面请求 HTTP 后端会被混合内容策略阻止，故此模式不可与 `androidScheme: "https"` 同用

配置方式：在 App 内提供设置页（或首次启动引导），将后端地址持久化到 Capacitor Preferences 插件。**v1.5 已完成前端 base URL 注入机制**（`web/src/api.ts` 的 `setApiBase(url)` 严格校验 + `apiUrl(path)` helper + `initApiBaseFromStorage` 启动从 localStorage 读取 + `SettingsPanel` 组件 UI 配置入口集成到 `LoginPage`）。PWA 场景 `apiBase` 默认空字符串，所有 `apiUrl("/api/...")` 返回 `/api/...`（与现有相对路径一致，PWA 行为不变）。L-11 原生壳场景用户通过 SettingsPanel 配置后端地址，持久化到 localStorage（v1.6 改为 Capacitor Preferences）。

> 注意：原生壳内嵌的 Web 资源从 `https://localhost`（`androidScheme: "https"`）加载，跨域请求后端需后端配置 CORS（**v1.5 已完成**，见 §3.2 跨域说明）。
>
> **v1.5 完成状态**：base URL 注入机制已实现（切片51），含 14 单元测试 + SettingsPanel 组件 + LoginPage 集成（⚙ 按钮切换 + 首次启动自动展开引导）。所有 fetch/WS/URL helper（`fileFrameURL`/`sourceFrameURL`/`proxyMediaURL`/`exportFileURL`/`previewFileURL`）均经 `apiUrl()` 拼接 apiBase，统一加 `credentials: "include"` 跨域发送 cookie。

### 3.4 与 PWA 的关系

Capacitor 内嵌的 Web 资源就是 `web/dist` 产物，二者同源同构：

- **资源同源**：`npm run build` 产出的 `web/dist` 同时用于 PWA 部署（NAS 静态目录）与 Capacitor 内嵌（`webDir: "dist"`）
- **SW 缓存策略生效**：Service Worker 在 Capacitor WebView 中仍然注册并生效（Android WebView 支持 SW），离线缓存策略与浏览器一致
- **manifest.json 仍生效**：standalone 配置在 WebView 中由 Capacitor 接管（原生壳本身即 standalone）
- **零前端改动**：现有 React 组件无需任何条件分支即可在原生壳中运行

### 3.5 鉴权与跨域 Cookie

现有后端鉴权采用 session/cookie 方式（`internal/auth`），cookie 在 `internal/api/api.go` 中显式设置 `SetSameSite(http.SameSiteLaxMode)`。Capacitor 原生壳（`https://localhost`）向后端（`https://nas.tail-xxxx.ts.net:8080`）发请求属跨站，Lax 模式下 POST 请求不发送 cookie，导致所有编辑/导出操作返回 401。这是 MVP 阶段 1 的硬阻塞。

解决方案（二选一）：

- **方案 A：调整 cookie 策略**：将后端 cookie 的 `SameSite` 改为 `None; Secure`（仅 HTTPS 生效），允许跨站发送 cookie。需同步配置 CORS `Access-Control-Allow-Credentials: true` 与明确的 `Access-Control-Allow-Origin: https://localhost`（不可用通配符 `*`）。
- **方案 B：改用 token 鉴权**：登录返回 token，前端通过 `Authorization` 头携带，避免跨域 cookie 问题。改动范围较大，需调整后端鉴权中间件与前端 `api.ts`。

> WebSocket 鉴权同样受此影响：`/ws/progress` 升级请求依赖 cookie 鉴权，SameSite=Lax 跨域时不发送 cookie，WS 连接无法建立。无论选方案 A 还是 B，WS 鉴权需与 HTTP 请求同步调整（方案 A 下 WS 升级请求携带 cookie；方案 B 下需在 WS 握手时通过 query 参数或子协议传递 token）。

### 3.6 TLS 证书信任（v1.6 范围）

> **范围声明**：TLS CA 信任属原生工程侧（Android `network_security_config.xml` 或 Tailscale MagicDNS 配置），不在 v1.5 代码改造范围。v1.5 仅完成 Web 层 CORS/SameSite/base URL 前置工作，TLS CA 信任留待 v1.6 L-11 MVP 原生工程实现。

Tailscale 的 `*.ts.net` HTTPS 使用 Tailscale 自签 CA，Android WebView 默认不信任该 CA。原生壳访问 `https://nas.tail-xxxx.ts.net:8080` 会 TLS 握手失败，此前未提及此问题。

解决方案（三选一）：

- **方案 A（推荐）：信任 Tailscale CA**：在 Android 工程中配置 `network_security_config.xml`，将 Tailscale CA 加入受信任 CA 列表。需用户在 Tailscale 管理后台导出 CA 证书并打包进 APK。
- **方案 B：MagicDNS + Let's Encrypt**：改用 Tailscale 的 MagicDNS 配合 Let's Encrypt 签发受公网信任的证书，WebView 默认信任，无需额外配置。需 Tailscale 网络开放 80/443 端口用于 ACME 挑战。
- **方案 C（不推荐）：局域网 IP + HTTP**：MVP 阶段使用 `http://192.168.1.100:8080`（明文无加密），需 `androidScheme: "http"` + `allowMixedContent: true`。仅用于开发调试，生产环境不推荐（无加密，凭证可被嗅探）。

---

## 4. 平台支持

### 4.1 Android（主平台）

- **目标设备**：华为鸿蒙 4.0（Android 兼容层，兼容 Android 12+ API）
- **minSdk**：24（Android 7.0）—— 覆盖 95%+ Android 设备，与 Capacitor 官方推荐一致
- **targetSdk**：跟随 Capacitor Android 模板默认值（当前 34）
- **构建工具**：Android Studio（Hedgehog 或更新版本）+ Gradle
- **签名**：调试签名用于内测，发布签名需用户自备 keystore

鸿蒙 4.0 兼容性说明：鸿蒙 4.0 提供 Android 应用兼容层（类似 GMS 替代），可正常运行标准 APK，Capacitor 原生插件（Haptics/Filesystem/Camera）调用标准 Android API，无需鸿蒙专属适配。

### 4.2 iOS（次平台，后续按需）

- **状态**：可选，后续按需支持
- **前置条件**：Mac + Xcode 15+ + Apple Developer 账号（$99/年）
- **构建步骤**：`npx cap add ios` → `npx cap open ios` → Xcode 构建 IPA
- **同一套 Web 资源**：iOS 与 Android 共用 web/dist，无需前端改动

---

## 5. 依赖清单（仅设计，不实际安装）

以下依赖为设计阶段规划，**本设计文档不引入任何实际 npm 依赖**，待后续实现迭代时安装：

### 5.1 Capacitor 核心

| 包名 | 用途 |
|---|---|
| `@capacitor/core` | Capacitor 运行时核心，提供 JS↔Native 桥接基础设施 |
| `@capacitor/android` | Android 平台运行时，`npx cap add android` 时自动引入 |
| `@capacitor/cli` | 命令行工具（`cap sync` / `cap open` / `cap copy`） |

### 5.2 官方插件（按需引入）

| 包名 | 用途 | 替代现有能力 |
|---|---|---|
| `@capacitor/app` | App 生命周期管理（前后台切换、返回键处理、URL scheme） | 浏览器 `visibilitychange` + `popstate` |
| `@capacitor/haptics` | 触觉反馈（impact/notification/selection 三种模式） | `navigator.vibrate(10)` |
| `@capacitor/filesystem` | 本地文件系统读写（缓存临时视频文件） | 无（浏览器沙箱限制） |
| `@capacitor/camera` | 相机/相册访问（增强 L-12 手机本地上传） | `<input type="file">` |
| `@capacitor/preferences` | 键值对持久化存储（后端地址配置） | `localStorage` |
| `@capacitor/status-bar` | 状态栏样式控制（沉浸式适配） | `<meta name="theme-color">` |

### 5.3 不引入的依赖

- 不引入 Ionic UI 组件库（现有前端用自研 CSS，无需替换）
- 不引入 React Native 或 Flutter（方案 B/C 已排除）
- 不引入任何原生推送 SDK（推送通知为阶段 3 可选项，待定）

---

## 6. 配置与构建流程

### 6.1 capacitor.config.json 配置

项目根目录新增 `capacitor.config.json`：

```json
{
  "appId": "com.newdocketcut.app",
  "appName": "手机视频编辑器",
  "webDir": "web/dist",
  "server": {
    "androidScheme": "https"
  },
  "android": {
    "allowMixedContent": false
  },
  "plugins": {
    "SplashScreen": {
      "launchShowDuration": 1000,
      "backgroundColor": "#0a0a0a",
      "showSpinner": false
    }
  }
}
```

说明：

- `appId`：Android 包名，反向域名格式
- `webDir`：指向 Vite 构建产物 `web/dist`（与 PWA 部署目录一致）
- `androidScheme: "https"`：WebView 用 https 协议加载本地资源，避免 mixed content 警告
- `allowMixedContent: false`：禁止混合内容（HTTPS 页面加载 HTTP 资源）。此配置仅适用于 Tailscale HTTPS 模式（推荐）；局域网 IP 模式需改用 `androidScheme: "http"` + `allowMixedContent: true`，两种模式互斥（见 §3.3）

> 后端地址切换：`server.url` 字段可选，若设置则 WebView 直接加载远程 URL（非内嵌资源）。本设计推荐内嵌资源模式（不设 `server.url`），后端 API 地址通过前端新增的 base URL 注入机制运行时配置（见 §3.3）。

### 6.2 构建步骤

```bash
# 1. 构建前端（产出 web/dist）
cd web
npm run build

# 2. 添加 Android 平台（首次执行，后续跳过）
cd ..
npx cap add android

# 3. 同步 Web 资源到原生工程
npx cap sync android

# 4. 打开 Android Studio 构建 APK
npx cap open android
# 在 Android Studio 中：Build → Build APK(s) → 生成 app-debug.apk
```

产物路径：`android/app/build/outputs/apk/debug/app-debug.apk`

### 6.3 迭代流程

前端代码变更后：

```bash
cd web && npm run build && cd ..
npx cap sync android
# Android Studio 中 Run / Rebuild
```

### 6.4 CI/CD 考虑（后续可选）

后续可用 GitHub Actions 自动构建 APK：

- 触发：push 到 `main` 分支或打 tag
- 步骤：`npm ci` → `npm run build` → `npx cap sync android` → `./gradlew assembleRelease`
- 签名：通过 GitHub Secrets 注入 keystore
- 产物：上传 APK 到 Release 或内测分发平台

CI/CD 为可选项，首版可手动构建。

---

## 7. 离线支持

### 7.1 复用 PWA Service Worker 缓存策略

现有 `web/public/sw.js` 已实现完整的路由策略表，在 Capacitor WebView 中仍然生效：

| 路由 | 策略 | 说明 |
|---|---|---|
| `/api/*` `/files/*` `/exports/*` | NetworkOnly | 动态资源绝不缓存，防切换项目看到旧视频 |
| `ws://` `wss://` | 直接放行 | WebSocket 升级请求不被 SW 拦截 |
| 静态 JS/CSS/字体（带哈希文件名） | CacheFirst | 不可变资源，优先缓存 |
| `index.html` 及其他 | NetworkFirst | 确保版本更新，离线回退缓存 |
| 缓存上限 | 100 条目 LRU | 防缓存膨胀 |

### 7.2 原生壳的离线优势

Capacitor 内嵌资源本身就是离线可用的：

- **Web 资源本地加载**：原生壳从 APK 内部读取 `web/dist`，无需网络即可加载 HTML/JS/CSS
- **首屏零网络依赖**：与 PWA 不同（PWA 首次访问需下载 SW + 静态资源），原生壳首次启动即可显示界面
- **SW 缓存仍生效**：WebView 中 SW 注册并缓存静态资源，二次启动等同 PWA 离线体验

### 7.3 后端 API 离线限制

后端 API 仍需网络访问 NAS 后端，离线模式下：

- **复用现有离线只读守卫**：EditorPage 中 50+ 处 `if (!online) return` 守卫禁止编辑操作，`OfflineBanner` 组件在 `online=false` 时顶部显示「网络已断开 · 只读模式」红条
- **只读模式**：健康检查失败时进入只读，禁止编辑/导出操作（现有 EditorPage 逻辑）
- **离线编辑不可用**：时间线数据来自 SQLite 后端，离线无法读写项目数据（与 PWA 一致，原生壳不引入离线编辑能力）

---

## 8. 原生增强

### 8.1 触觉反馈（替代 navigator.vibrate）

现有实现（`web/src/Timeline.tsx`）：

```typescript
// 磁吸命中触觉反馈（line 809）
try { navigator.vibrate?.(10); } catch { /* 不支持 vibrate 的设备忽略 */ }

// 长按拖动触觉反馈（line 678）
try { navigator.vibrate?.(10); } catch { /* 不支持 vibrate 的设备忽略 */ }
```

原生增强方案（运行时判断平台，PWA 行为不变）：

```typescript
import { Capacitor } from '@capacitor/core';
import { Haptics, ImpactStyle } from '@capacitor/haptics';

async function hapticLight() {
  if (Capacitor.isNativePlatform()) {
    await Haptics.impact({ style: ImpactStyle.Light });
  } else {
    try { navigator.vibrate?.(10); } catch { /* 浏览器不支持时忽略 */ }
  }
}

// 替换 Timeline.tsx 中的调用
// 原：try { navigator.vibrate?.(10); } catch {}
// 新：hapticLight();
```

优势：

- navigator.vibrate 在部分 Android WebView（含鸿蒙 4.0）中可用但行为不一致，部分版本被禁用；MVP 阶段保持 navigator.vibrate 即可（降级为无触觉，不影响功能），原生增强阶段建议替换为 Capacitor Haptics 保证一致性
- Capacitor Haptics 调用 Android `Vibrator` 系统服务，行为稳定
- `ImpactStyle.Light` 提供比 `vibrate(10)` 更精细的触觉曲线

### 8.2 文件选择器（增强 L-12 手机本地上传）

现有实现：`<input type="file" accept="video/*">`，受浏览器沙箱限制，部分机型无法直接访问相册。

原生增强方案（增强 L-12 手机本地上传）：

```typescript
import { Camera, CameraResultType, CameraSource } from '@capacitor/camera';

async function pickVideoFromGallery() {
  const photo = await Camera.getPhoto({
    quality: 100,
    allowEditing: false,
    resultType: CameraResultType.Uri,
    source: CameraSource.Photos, // 仅相册，不调相机
    mediaType: 'video', // 仅视频（需 Capacitor Camera 5+）
  });

  // photo.webPath 可用于 fetch 上传到后端
  const res = await fetch(photo.webPath!);
  const blob = await res.blob();
  // 复用现有上传逻辑（api.ts uploadSource）
  return blob;
}
```

平台判断：`Capacitor.isNativePlatform()` 时用 Camera 插件，否则降级到 `<input type="file">`。

### 8.3 推送通知（后续可选）

场景：长视频导出耗时数分钟，用户切后台等待，导出完成后原生通知提醒。

- **阶段 3 可选项**：首版不实现
- **方案**：`@capacitor/local-notifications`（本地通知，无需 FCM）或 `@capacitor/push-notifications`（FCM 推送，需 Google 服务，鸿蒙需替代方案）
- **触发点**：后端 WebSocket 推送 `export.complete` 事件 → 前端检测到 App 在后台 → 调用本地通知

### 8.4 状态栏沉浸式适配（v1.7 代码层完成）

现有 index.html 已配置 `viewport-fit=cover`，PWA 在浏览器中由 `theme-color` meta 控制状态栏颜色。原生壳中通过 `@capacitor/status-bar` 精确控制：

```typescript
import { StatusBar, Style } from '@capacitor/status-bar';

// App 启动时设置状态栏暗色
StatusBar.setOverlaysWebView({ overlay: true });  // 沉浸式，内容延伸到状态栏下方
StatusBar.setStyle({ style: Style.Dark });
```

**v1.7 代码层实现**（`web/src/native.ts::setStatusBarStyle`）：
- 动态 import + isNativePlatform 守卫 + try/catch 浏览器静默降级（模式与 hapticLight 一致）
- main.tsx bootstrap 中 fire-and-forget 调用（不阻塞首屏渲染）
- capacitor.config.json 配置 StatusBar 插件（overlaysWebView: true + style: DARK）
- 不调用 setBackgroundColor（overlay 模式下靠 theme-color + safe-area 配合）

安全区适配：现有 CSS 已用 `env(safe-area-inset-*)`，原生壳中 viewport-fit=cover 生效，安全区行为与浏览器一致。

**真机验证待办**：overlaysWebView 行为 + setStyle(Style.Dark) + env(safe-area-inset-top) 配合需 Android 真机确认。

---

## 9. 实现路线图

### 阶段 1：最小可用（MVP）

**目标**：Capacitor 壳打包现有 PWA，验证基本编辑流程。

- ✅ 安装 Capacitor 依赖（core + cli + haptics + camera + preferences，v1.6 代码层完成）
- ✅ 新增 `capacitor.config.json`（v1.6 完成，appId/webDir/androidScheme 配置）
- ⬜ `npx cap add android` + `npx cap sync`（用户手动执行，需 JDK 17+）
- ⬜ Android Studio 构建 APK（用户手动执行）
- ⬜ 真机验证：启动 App → 配置后端地址 → 登录 → 编辑时间线 → 导出
- ⬜ 验证 SW 离线缓存生效（飞行模式下加载界面）
- ⬜ 验证 OfflineBanner 只读守卫生效

**代码层状态**：v1.6 已完成（capacitor.config.json + network_security_config.xml 模板 + BUILD.md 构建文档）
**工程层状态**：需用户升级 JDK 17+ 后按 `docs/l-11-android/BUILD.md` 手动执行

### 阶段 2：原生增强

**目标**：引入触觉反馈 + 文件选择器原生能力。

- ✅ 安装 `@capacitor/haptics` + `@capacitor/camera` + `@capacitor/preferences`（v1.6 完成）
- ✅ Timeline.tsx 中 `navigator.vibrate` → `hapticLight()` 封装（运行时平台判断，v1.6 完成，含 snap 节流优化）
- ✅ SourceBrowser.tsx 新增"📷 相册"按钮（Camera.chooseFromGallery + 运行时平台判断，v1.6 完成）
- ✅ 后端地址配置双写策略（localStorage 同步 + Preferences 异步，v1.6 完成）
- ✅ main.tsx bootstrap 阻塞式启动（原生壳先从 Preferences 恢复 apiBase 再 render，v1.6 完成）
- ⬜ 真机验证触觉反馈在磁吸/长按时触发
- ⬜ 真机验证相册选视频上传到 NAS

**代码层状态**：v1.6 已完成（native.ts helper + 16 测试 + Timeline/SourceBrowser/SettingsPanel/main.tsx 改造）
**工程层状态**：需真机验证

### 阶段 3：可选增强

**目标**：推送通知 + CI/CD（按需）。状态栏沉浸式已提前到 v1.7 代码层完成。

- ✅ 安装 `@capacitor/status-bar`（v1.7 完成，状态栏沉浸式代码层集成）
- ✅ `native.ts::setStatusBarStyle` helper（v1.7 完成，动态 import + isNativePlatform 守卫 + try/catch 浏览器静默降级）
- ✅ `main.tsx` bootstrap 调用 setStatusBarStyle fire-and-forget（v1.7 完成）
- ✅ `capacitor.config.json` 配置 StatusBar 插件（v1.7 完成，overlaysWebView: true + style: DARK）
- ⬜ 状态栏沉浸式真机验证（需 Android 真机确认 overlaysWebView 行为 + safe-area 配合）
- ⬜ 安装 `@capacitor/local-notifications`（推送通知，首版不实现）
- ⬜ 导出完成本地通知（后台检测 WebSocket 事件）
- ⬜ CI/CD GitHub Actions 自动构建 APK

**验收标准**：状态栏颜色与暗色主题一致（v1.7 代码层完成，真机验证待办）；App 后台时导出完成收到通知（首版不实现）。

---

## 10. 不实现项说明

- **代码层已完成（v1.5-v1.7）**：CORS/SameSite、apiBase 跨域、Capacitor MVP（native.ts/haptics/camera/preferences）、状态栏沉浸式均已落地；依赖已写入 `package.json`/`package-lock.json`。**工程层待用户执行**：`npx cap add android`、APK 构建、真机验证（详见 `docs/l-11-android/BUILD.md`）。
- **iOS 支持为可选项**：需 Mac + Xcode 环境，首版仅 Android。
- **不重写前端**：原生壳复用现有 React 前端，不引入 React Native 或其他原生 UI 框架。
- **后端改动最小**：v1.5 已新增 CORS 中间件与 cookie SameSite 可配置以支持跨域鉴权（见 §3.2、§3.5），其余 Go (Gin) + SQLite + FFmpeg 业务逻辑零改动。
- **不引入 Ionic UI 库**：现有前端用自研 CSS，无需替换为 Ionic 组件。

---

本设计文档代码层实现已完成（v2.7），工程层 APK/真机验证留作用户手动执行。

---

## 修订记录

- 2026-07-08：对抗性审核修复 5 P0 + 6 P1（CORS/base URL/SameSite/TLS CA/路由清单/复用率/vibrate/OfflineBanner/androidScheme/混合内容/WS 鉴权）
- 2026-07-08（v1.7）：§8.4 状态栏沉浸式标注 v1.7 代码层完成（setStatusBarStyle helper + fire-and-forget + capacitor.config.json StatusBar 插件）；§9 阶段 3 状态栏从"可选增强"提前到 v1.7 代码层完成（推送通知+CI/CD 仍留阶段 3）
