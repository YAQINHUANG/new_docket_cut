# v5.9 对抗性红队报告

**日期**: 2026-07-18
**基线**: v5.6（累计攻击面 118）
**本轮新增攻击面**: 6（全部闭合）→ **累计 124**

## 攻击面清单

| ID | 攻击 / 失败模式 | 严重度 | 状态 | 缓解 |
|----|-----------------|--------|------|------|
| A1 | DB 被污染时 export/exportCheck 读取 DataDir 外任意文件（任意文件读取+存在性探测） | P1 | ✅ | pathInDataDir 纵深防御与 strip/waveform 对齐 |
| A2 | proxy 回退 probe 失败 → 用 4K 尺寸导出 720p proxy → 拉伸失真 | P1 | ✅ | probe 失败+usingProxy 时返回 error 拒绝导出 |
| A3 | exportCheck 对空 Path 走 proxy 回退返回 ok=true，但 export 直接 400 → 用户看到绿色预检却硬失败 | P1 | ✅ | exportCheck 空 Path 直接计 missing，行为对齐 |
| A4 | 相册选择期间点击"上传文件"按钮 → 两个 uploadSource 并发，进度条互相覆盖 | P1 | ✅ | 上传按钮 disabled 补 picking + uploadingRef 同步守卫 |
| A5 | 双击粘贴按钮 → 两次 pasteClip 用相同 after_clip_id 插入重复片段 | P1 | ✅ | handlePaste 补 pastingRef 防双击守卫 |
| A6 | iOS Safari 聚焦 fontSize<16 的按钮 → 页面自动缩放破坏布局 | P1 | ✅ | 内联 fontSize:12 → 16 |

## 红队场景

1. **A1 路径穿越**：管理员误配或 DB 注入 `src.Path="/etc/passwd"` → export 触发 ffmpeg 读取 → 修复后 pathInDataDir 拒绝。
2. **A2 拉伸失真**：导入 4K 视频 → 删除 uploads 原始文件 → proxy 文件损坏使 probe 失败 → 修复前用 4K 尺寸导出 720p proxy 拉伸，修复后导出失败提示用户。
3. **A3 预检假阳性**：source.Path="" 但 ProxyPath 存在 → exportCheck 返回 ok=true → 用户点导出却 400 → 修复后 exportCheck 计 missing 返回 ok=false。
4. **A4 上传并发**：点击📷相册 → picking=true → 点击上传文件 → 两个上传并发 → 修复后上传按钮 disabled。
5. **A5 重复粘贴**：双击粘贴按钮 → 两次 pasteClip → 修复后 pastingRef 拦截第二次。
6. **A6 iOS 缩放**：iOS Safari 点击 fontSize:12 按钮 → 页面放大 → 修复后 fontSize:16。

## 结论

6 个新攻击面全部闭合；无残留 P0。v5.7/v5.8 跳过的正式对抗审查文档本轮补齐。已知债务（P2-BE-1 磁盘膨胀等）登记 v5.10。
