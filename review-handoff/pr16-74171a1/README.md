# PR #16 阶段一整改验收交接

适用审核提交为 `74171a158ae523f655d6a8abde9cfff4a9f66960`，上一版为 `c28497f2cb6d667f4443c569285a740dffe7af91`。2026 年 12 月 2 日按上轮已记录的结果整理，供整改和复验共用。本次没有重跑业务测试。

## 原包状态

上轮的 `回归用例.zip` 有 **169 个条目、314,535 字节**。当时核验的 SHA-256 为 `a757d00b0016a01321f981ea692224cb755b9a881e593ee7ad8e1669cbdf529b`。原审核工作区容器启动超时，目前未取回原包。随本清单提供的是文字验收条件和能在此提交找到的 11 个仓库测试入口。原包另含独立用例、生成夹具和实测日志，仍待补交。Actions 的 `docket-cut-v1.0.0-rc1-install` 是安装包。

## 六项整改验收

| 项目 | 上轮发生了什么 | 怎样确认可以关闭 |
|---|---|---|
| 1. 其他项目正在用的原片 | 素材挂载暂时为空或不可遍历时，启动清理、A 导出完成或取消、A 确认删除可能移除 B 的原片。一个在线场景中，B 可从素材浏览器选入 A 尚在上传的临时文件。A 完成或取消后，B 的默认原画导出返回 409。 | 覆盖同路径、双挂载、单文件别名、绝对及相对旧项目路径、直接升级和正式还原。分别在在线、暂失、恢复三态检查真实磁盘文件、B 的时间线和默认原画导出。文件身份无法确认时保留原片，有凭据且无引用的快照仍能回收。上传期间的临时名不能经单选或批量成为永久素材。 |
| 2. 成片改版与删除回执 | 两份视频仅中间一秒静音，大小和首尾相同、完整 SHA 已变。历史仍允许播放并实际删除改版。另有一次服务端已经返回共享保护，浏览器随后刷新 GET 断网，仍显示旧的 NAS 手工删除位置。 | 覆盖原版、仅中段编辑、换文件、移走再放回、共享和解除共享、转移、短暂读错，并覆盖 DELETE 成功后下一次 GET 失败。逐项核对磁盘、播放内容、服务回执及页面指引。 |
| 3. 导出色彩 | 流头未声明传递函数、18/18 个解码帧均明确标 HLG 或 PQ 的 HEVC 被按 SDR 处理，最大通道误差为 36／69。普通 BT.601 与 sRGB 在有限范围误差为 29／14。部分最终 H.264 和 HEVC 没有完整 Rec.709 信令。 | 对原画、用户同意的代理、正放、倒放及混剪，用独立 SDR 参考比较解码像素。覆盖流头与逐帧两种标记、有限和全范围。同时检查最终码流和 MP4 色彩描述。一次普通探测错误应能恢复，持续失败应不发布文件。 |
| 4. 导入活跃时限 | 325 秒短片替换长片，第 31 分钟仍在读，直到 86 分 39.867 秒才失败。反方向把 975 秒换成 1,299.984 秒有效长片，读取 31 分钟后，本版在完整媒体探测前失败，前版能产出两档代理。 | 短换长和长换短均须覆盖，包含历史行缺完整摘要。在完整读取前、读取中和读完后检查 30／80 分钟边界。核对耗时、数据库状态、真实代理文件。同一份 20 分钟手机原片仍应保留 80 分钟活跃预算，队列及等锁时间独立。 |
| 5. 设置与实际权限 | 仅关键帧命令目录只读时，两个设置页均报保存成片不可用，普通成片仍可播放，有缩放关键帧才失败。已有安装仅数据根只读时也会误报。 | 分别比对两个设置页、首次启动、真实上传、已有片段的普通与关键帧导出。覆盖数据根、已有子目录、只读暂存锁、可写但暂时被占用的锁。 |
| 6. 安装、备份、恢复 | 四种权限下的 NFS 数据目录均可生成归档。正式恢复无法进入启用 root_squash、应用账号拥有的 0700 新目录，恢复到本地可用原密码读回项目。同一 Compose 项目及数据卷执行备份时改用配置 B，归档可以成功，但原配置 A 的账户在恢复后返回 401。 | 从正式包建立项目，备份并恢复到声明支持的盘，再用原账号登录读回原项目。覆盖本地与 NFS、私有配置、旧锁与不同 UID、运行配置和备份配置不一致、其他实例占端口、空文件和无关 SQLite。记录退出码、实际配置、数据库及登录结果。 |

在线可读双挂载的已登记引用、只读暂存锁提示、五类缺单项标签的 SDR 导入、官方默认 Compose 的实例健康识别，均有上轮已通过的对照。实体飞牛 NAS、安卓、真实 QSV 及用户 HTTPS 留在阶段二。

## 仓库内已有的自动化对照

在要核验的检出目录内记录实际提交，并运行以下命令。三个真实 bind mount 子测试需要有挂载能力的隔离 Linux。检查每个子测试是通过还是跳过。以下入口用作已有行为对照，六项业务反例另按上表验收。

```sh
git rev-parse HEAD
go test -tags test -count=1 -v -run '^(TestExportDeletionAndHistoryRecheckFileReferences|TestLiveAndStartupStagingPreserveReferencedFile|TestExportPhoneColorMatchesSDRReference|TestExportRetriesColorProbeOrFailsBeforeEncoding|TestImportWithOneMissingPhoneColorTag|TestReplacementCannotKeepLongerSourceProcessingBudget|TestDataDirectoryDetectsReadOnlyStagingLock|TestImportUsesConfirmedShorterDuration)$' ./internal/api
go test -tags test -count=1 -v -run '^(TestHealthCheckUsesConfiguredListener|TestHealthCheckRejectsOtherRunningInstance)$' ./cmd/server
go test -tags test -count=1 -v -run '^TestSourcePathLeaseWriteBlocksReadThroughFileAlias$' ./internal/store
```

请在同一 PR 回报修订提交、实际运行的用例、各项结果、尚未运行的条件及原因。原审核包取回后可按上方摘要验明同一份文件。

[阶段 PR](https://github.com/YAQINHUANG/new_docket_cut/pull/16) · [对应提交的 CI](https://github.com/YAQINHUANG/new_docket_cut/actions/runs/46652595212)
