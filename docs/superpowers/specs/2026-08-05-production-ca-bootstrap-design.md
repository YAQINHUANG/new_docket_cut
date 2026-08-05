# Android 生产 CA bootstrap 接入设计

修订历史:

- V1 (2026-08-05): 明确生产 CA 的可选注入、主机范围和 fail-closed 行为。
- V2 (2026-08-05): 实现时收紧为有效 X.509 PEM 单证书，并拒绝把私钥随 CA 打包进 APK。

## 1. 背景与问题

`docs/l-11-android/BUILD.md` 要求用户提供生产 HTTPS CA，但 `scripts/bootstrap-android-v539.ps1` 当前始终复制 system-only 主配置。用户即使准备好 CA，也没有可重复的构建入口；debug 的 user CA 只能用于 5554 受控替代测试，不能进入 release。

## 2. 目标与非目标

目标：

- bootstrap 可选接收生产 CA 文件和目标主机名。
- CA 只写入 ignored 的 Android `res/raw`，不进入仓库。
- 主/release 网络安全配置只对指定主机信任该 CA，同时继续禁止明文和 user CA。
- 未提供 CA 时保持现有 system-only 语义，并输出明确状态。
- 发现遗留生产 CA 但本次未显式提供参数时 fail-closed，避免误打包旧证书。

非目标：

- 不生成、下载或猜测 CA。
- 不把 debug user CA、全局 user CA 或明文 HTTP 带入 release。
- 不修改签名、服务部署、真实 fnOS 配置或远端状态。

## 3. 方案

新增 `docs/l-11-android/network_security_config.production.xml` 模板，包含 `__PRODUCTION_HOST__` 与 `@raw/production_ca` 占位符。bootstrap 增加可选 `-ProductionCaPath`、`-ProductionHost`：

1. 两个参数都为空：复制现有 system-only 主模板，输出 `android_bootstrap_production_ca=NOT_PROVIDED`。
2. 只提供其中一个：立即失败，避免半配置。
3. 两者均提供：校验文件存在且为不含私钥的单个有效 X.509 PEM 证书，主机名限制为 DNS/IP 字符集，复制为 `production_ca.pem`，替换模板占位符并输出 `CONFIGURED`。
4. 目标 raw 目录中存在 `production_ca.pem` 但本次未提供 CA：立即失败，不静默删除或复用旧证书。

debug 模板保持 `system + user`，仅用于 5554 受控自签名证书；主/release 永不信任 user CA。

## 4. 验证与回滚

- 新增 PowerShell Pester 夹具测试，使用临时仓库验证配置、复制、无 CA fallback 和遗留 CA fail-closed。
- 运行 bootstrap 现有安全门禁、Android debug 构建、Markdownlint、CodeGraph 与相关回归。
- 回滚只需删除新增模板/契约和 bootstrap 参数改动；生产 CA 不写入 tracked 文件。
