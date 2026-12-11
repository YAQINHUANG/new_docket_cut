# Docket Cut RC1 阶段二试用清单

试用版为 `v1.0.0-rc1`（`7a2dbd2`），需要 Intel 或 AMD 64 位飞牛 NAS。安装包和镜像已发布，已核验可直接下载。飞牛安装、安卓真机和弱网试用在阶段二记录。[RC1 发布页](https://github.com/YAQINHUANG/new_docket_cut/releases/tag/v1.0.0-rc1)

## 在飞牛上装好并登录

1. 下载 `docket-cut-v1.0.0-rc1.tar.gz`，在飞牛「文件管理」里解压到一个新的应用目录。打开里面的 `docket-cut` 文件夹。[下载安装包](https://github.com/YAQINHUANG/new_docket_cut/releases/download/v1.0.0-rc1/docket-cut-v1.0.0-rc1.tar.gz)
2. 在这个文件夹里建 `media` 和 `data` 两个目录，把 `config.example.yaml` 复制成 `config.yaml`。放 3–5 段有声试用视频的副本到 `media`，至少有一段竖屏、一段 4K、一段超过 5 分钟。用飞牛的本机硬盘存放 `data`。
3. 在飞牛终端执行下面一行生成密码哈希。输入你自己选的密码并按回车，将输出的一整行粘贴进 `config.yaml` 的 `password_hash` 引号里。登录时用你选的原密码。[密码设置说明](https://github.com/YAQINHUANG/new_docket_cut/blob/v1.0.0-rc1/docs/install/README.md#2-准备目录和密码)

   ```sh
   docker run --rm -it ghcr.io/yaqinhuang/new_docket_cut:v1.0.0-rc1 /app/hashpw
   ```

4. 打开飞牛「Docker」→「Compose」→「新增项目」。首次安装可用项目名 `docket-cut`，选择解压的文件夹和其中的 `docker-compose.yml`，然后部署。等「容器」列表里的应用显示正在运行。[飞牛界面启动步骤](https://github.com/YAQINHUANG/new_docket_cut/blob/v1.0.0-rc1/docs/install/README.md#3-启动应用)
5. 同一 Wi-Fi 下，先在电脑 Chrome，再在安卓 Chrome 打开 `http://飞牛的局域网地址:8080`。用 `admin` 和刚选的密码登录。进入编辑页的「预览设置」，检查「数据目录自检」和当前编码方式。[首次登录](https://github.com/YAQINHUANG/new_docket_cut/blob/v1.0.0-rc1/docs/install/README.md#4-在安卓-chrome-登录和试剪)

如果已经装过旧版并想带入项目，先按正式说明备份旧数据并恢复到新目录，再把新版指向恢复出的副本。[升级与回退](https://github.com/YAQINHUANG/new_docket_cut/blob/v1.0.0-rc1/docs/install/README.md#7-升级与回退)

## 逐项试用

用试剪项目先在电脑走一遍，再在安卓 Chrome 竖屏走一遍。手机先用家里 Wi-Fi，再用手机流量和现有异地组网的 HTTPS 地址复测。可分两次完成。[阶段二计划](https://github.com/YAQINHUANG/new_docket_cut/blob/v1.0.0-rc1/docs/superpowers/plans/2026-11-30-v1-delivery-plan-claude.md#3-阶段二真机试用与调优rc2)

| 项目 | 怎么试 | 应该看到什么 |
| --- | --- | --- |
| 1 登录与导入 | 登录、新建「RC1 试剪」。在「素材」里从 NAS 多选视频并导入。长片还在准备时，先用已经就绪的素材剪几下。 | 视频逐段变为就绪。等待时还能编辑已就绪的片段。 |
| 2 时间线与剪辑 | 分别试「插入到当前之后」和「追加到末尾」。滑动时间线定位，试分割、删除片段、拖动换顺序、和下一段合并、「副本」、复制和粘贴、剪切和粘贴、跨项目粘贴、替换片段、复制和粘贴属性、跳到剪辑点。可先分割同一视频，再用分出的相邻两段试合并。 | 播放头在中间，时间线从它底下滚动。选中片段有工具条，删掉片段后后面自动补齐。接近剪辑点时会吸附、有辅助线，手机支持振动时能感到提示。操作后的顺序和画面符合预期。 |
| 3 画面变换 | 切换横竖比例。在手机预览里双指缩放、旋转和平移，再在「属性」里调整数值，试一次旋转 90°、镜像与翻转。 | 改预览时面板数值随动，改面板时画面也随动。 |
| 4 播放与定位 | 播放、暂停、全屏、拖时间线定位，再逐帧前后走。 | 松手后停在选中的画面。逐帧只走一帧，时间码与当前位置一致，显示向下取整。 |
| 5 撤销与重做 | 第 2、3 项的每类编辑操作之后分别按撤销、重做。 | 撤销后回到改动前，重做恢复刚才的结果。时间线和预览一致。 |
| 6 导出 | 用约 1 分钟、有画面和声音的时间线，分别导出 1080p 和 4K。记录实际编码方式和用时。如果碰到失败，记录提示并试重试。 | 能选导出参数并看进度。完成后能播放，片长、画面和声音与刚才的剪辑一致。Intel 核显可用时核对 QSV，软件编码也记录实际耗时。 |
| 7 保存、重开与断网 | 在试剪项目里做一个可辨认的改动，等保存后关闭浏览器再打开。再用 HTTPS 页面断开手机网络，试试看能否编辑，随后恢复网络。 | 重新打开保留编辑结果。断网时提示只读，连回后可继续，断网前的进度仍在。 |
| 8 安卓竖屏、桌面入口与弱网 | 用 HTTPS 打开，点 Chrome「⋮」→「添加到主屏幕」或「安装应用」。从桌面图标打开，试播放、触摸剪辑、导出和断网。用手机流量时先选「自动」，再试「流畅优先（480p）」和「清晰优先（720p）」。 | 竖屏主要按钮能按到，时间线跟手，播放没有明显跳帧。慢网下自动档可降到 480p，拖动不卡死，松手后能看到正确画面。桌面入口能打开应用。 |

从已有的组网 HTTPS 地址开始验证添加到桌面和离线行为。如果还没有这个地址，先完成局域网登录，再根据现有组网方式设置 HTTPS。[HTTPS 访问说明](https://github.com/YAQINHUANG/new_docket_cut/blob/v1.0.0-rc1/docs/install/README.md#5-用-https-访问)

## 怎么记试用结果

- 每项记「通过」或写一句遇到的现象，带上「电脑」「手机 Wi-Fi」或「手机流量」。
- 首帧目标小于 1 秒，拖动定位目标是至少 95% 的操作小于 300 毫秒。方便时录下首次打开预览和连续定位的过程，可以从录屏核对时间、掉帧和明显卡顿。时间线每帧小于 16 毫秒的目标在安卓真机性能记录里核对。
- 导出记两次用时和设置里显示的编码方式。看到错误就发提示文字或截图，遮住密码和私人地址即可。

[需求第 13 节](https://github.com/YAQINHUANG/new_docket_cut/blob/v1.0.0-rc1/docs/superpowers/specs/2026-06-01-mobile-video-editor-requirements.md#13-首版验收基线)
