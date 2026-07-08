# L-11 Android 原生壳构建指南 (v1.6)

## 概述

本指南说明如何使用 Capacitor 将现有 PWA 前端打包为 Android APK，用于 L-11 手机原生 App MVP。

通过 Capacitor WebView 壳技术，前端 `web/dist` 产物被嵌入到原生 Android 工程中，配合 Tailscale 内网穿透实现 HTTPS 访问 NAS 后端，最终在 L-11 手机上以原生 App 形态运行（含离线缓存、触觉反馈、相册选视频等能力）。

## 前置环境要求

- **JDK 17+**：Capacitor 7+ 要求，需用户升级，当前开发机 Java 8 不兼容
- **Android Studio Hedgehog (2023.1.1) 或更新版本**
- **Android SDK 34**：targetSdk 跟随 Capacitor 模板默认值
- **Gradle 8.x**：Capacitor 7+ 要求，Android Studio 自带，无需单独安装
- **Node.js 20+**：与 Dockerfile 一致，用于构建前端
- **Tailscale 账号**：用于 HTTPS 访问 NAS 后端

## 构建步骤

> 所有命令在项目根目录 `e:\Qin\ai\new_docket_cut` 执行，**非 `web/` 子目录**。

1. 构建前端：`cd web && npm run build && cd ..`
2. 添加 Android 平台（首次）：`npx cap add android`
3. 同步 Web 资源：`npx cap sync android`
4. 打开 Android Studio：`npx cap open android`
5. Android Studio: Build → Build APK(s) → 生成 `app-debug.apk`
6. 产物路径：`android/app/build/outputs/apk/debug/app-debug.apk`

## TLS CA 信任配置（Tailscale HTTPS 必需）

由于 NAS 后端通过 Tailscale 自签 CA 提供 HTTPS 服务，Android WebView 默认不信任该 CA，需手动配置信任链。

1. 在 Tailscale 管理后台导出 CA 证书（Base64 PEM 格式）
2. 保存为 `android/app/src/main/res/raw/tailscale_ca.pem`
3. 复制 `docs/l-11-android/network_security_config.xml` 到 `android/app/src/main/res/xml/network_security_config.xml`
4. 在 `android/app/src/main/AndroidManifest.xml` 的 `<application>` 标签添加 `android:networkSecurityConfig="@xml/network_security_config"`

## 后端跨域配置（config.yaml）

原生壳从 `https://localhost` 加载，后端 API 在 `https://nas.tail-xxxx.ts.net:8080`，属跨域。需在 `config.yaml` 配置：

```yaml
server:
  cors_allowed_origins: ["https://localhost"]
auth:
  cookie_samesite: "none"
```

说明：
- `cors_allowed_origins` 必须包含 `https://localhost`（Capacitor 原生壳的 origin）
- `cookie_samesite: "none"` 允许跨站 cookie，`Secure` 属性由后端自动派生（sameSite=none 时强制 Secure=true，无需单独配置，要求后端 HTTPS）
- 默认 PWA 同源场景下无需此配置，仅原生壳访问时启用

## 真机验证步骤

1. 手机开启 USB 调试，连接电脑
2. Android Studio 中 Run 或 `adb install app-debug.apk`
3. 启动 App → 在设置面板配置后端地址（`https://nas.tail-xxxx.ts.net:8080`）
4. 登录 → 编辑时间线 → 导出
5. 验证 SW 离线缓存（飞行模式加载界面）
6. 验证触觉反馈（磁吸/长按时）
7. 验证相册选视频上传

## 常见问题

- **Java 版本不符**：升级 JDK 17+，设置 `JAVA_HOME`
- **Capacitor sync 失败**：检查 `web/dist` 是否存在（先 `npm run build`）
- **WebView 白屏**：检查 `AndroidManifest.xml` 网络权限 + `network_security_config.xml` 配置
- **TLS 握手失败**：确认 `tailscale_ca.pem` 已放入 `res/raw/` + `network_security_config.xml` 已配置
- **Gradle 版本冲突**：使用 Android Studio 自带 Gradle 8.x，勿手动降级
- **跨域 401**：确认 `config.yaml` `cors_allowed_origins` 包含 `https://localhost` + `cookie_samesite=none`

## 迭代流程（前端代码变更后）

```bash
cd web && npm run build && cd ..
npx cap sync android
# Android Studio 中 Run / Rebuild
```
