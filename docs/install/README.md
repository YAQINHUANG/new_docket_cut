# 飞牛 NAS 安装与试用 v1.0.0-rc1

## 1. 下载安装包

打开 GitHub 的版本页面，在「Assets」里下载 `docket-cut-v1.0.0-rc1.tar.gz`。在飞牛「文件管理」中把压缩包解压到单独的应用目录。打开解压得到的 `docket-cut` 文件夹，你会看到 `docker-compose.yml`、`config.example.yaml`、`scripts` 和这份说明。镜像适用于 Intel 或 AMD 64 位飞牛设备。[下载页面](https://github.com/YAQINHUANG/new_docket_cut/releases/tag/v1.0.0-rc1)

镜像地址是 `ghcr.io/yaqinhuang/new_docket_cut:v1.0.0-rc1`。如果 GHCR 要求登录，在飞牛 Docker 的仓库设置中填写 `ghcr.io`、有软件包读取权限的 GitHub 用户名及带 `read:packages` 权限的令牌。在终端生成密码或拉取私有镜像前，先运行 `docker login ghcr.io`，在提示处输入同样的信息。安装包可见性和镜像读取权限由发布者配置。[GitHub 镜像仓库登录说明](https://docs.github.com/zh/packages/working-with-a-github-packages-registry/working-with-the-container-registry)

## 2. 准备目录和密码

1. 在解压目录里创建 `media` 和 `data` 两个文件夹，并把 `config.example.yaml` 复制为 `config.yaml`。在飞牛上可用第一个管理员准备目录和默认素材，应用使用和该账号相同的用户编号读取素材。
2. `media` 放要导入的原片。应用只读这个目录。`data` 保存项目、上传原片、预览和成片，应用要有写入权限。请为它留出足够的磁盘空间。
3. 首次连接飞牛终端时，可由第一个管理员在飞牛「设置」的「SSH」页面开启服务，再从同一局域网的电脑终端运行 `ssh 管理员用户名@飞牛IP`，将两处文字换成自己的信息。运行下面命令后，输入你想用的应用密码并按回车，复制输出的一整行哈希。输入密码时屏幕不会显示字符。[飞牛 SSH 权限说明](https://help.fnnas.com/articles/v1/contact/user-role)

   ```sh
   docker run --rm -it ghcr.io/yaqinhuang/new_docket_cut:v1.0.0-rc1 /app/hashpw
   ```

4. 用文本编辑器打开 `config.yaml`。在 `password_hash:` 的引号里粘贴整行哈希，保留引号。用户名默认是 `admin`。安装包的 `data_dir: "./data"` 和 `media_roots` 下的 `"/app/media"` 都指向容器里的文件夹，保留原样即可。

### 使用已经存有视频的共享文件夹

1. 在飞牛「文件管理」找到素材文件夹，右键点「详细信息」和「复制原始路径」。记下目录在 NAS 上的**绝对路径**，例如 `/vol1/@team/我的视频`。
2. 应用在容器内以用户编号 **1000** 运行，飞牛对应的是初始化时创建的第一个管理员。该账号已经能读取文件时，可以跳过下一步。[飞牛管理员说明](https://help.fnnas.com/articles/v1/contact/user-role)
3. 如果素材在「我的文件」中，以文件所有者登录，右键点击该文件夹并选择「共享给设备内的用户」，给第一个管理员选「只读」，保存共享。如果素材在「团队文件」，以管理员登录，右键点击该文件夹并打开「成员权限」，在「权限预览」确认第一个管理员可以读取。容器仍以只读方式挂载媒体。[飞牛个人文件权限](https://help.fnnas.com/articles/v1/file/share) · [飞牛团队文件权限](https://help.fnnas.com/articles/v1/file/team)
4. 在安装目录创建名为 `.env` 的文件，填入真实路径。第二行只在你把应用数据放在别处时需要。飞牛文件管理可能需要启用「显示隐藏文件」才能看到 `.env`。

   ```dotenv
   DOCKET_MEDIA_DIR='/vol1/@team/我的视频'
   DOCKET_DATA_DIR='/vol1/剪辑应用数据'
   ```

### 使用机械盘存放归档

1. 用飞牛第一个管理员在机械盘上建一个专给剪辑用的文件夹，记下实际路径，如 `/vol2/剪辑归档`。这个账号（编号 **1000**）需要读写权限。如果是其他账号创建的目录，可按上面的共享步骤选择「读写」。
2. 在 `docker-compose.yml` 的 `app` → `volumes` 下加入这行。冒号前是飞牛上的实际目录，冒号后是容器里的挂载位置。

   ```yaml
      - '/vol2/剪辑归档:/app/archive'
   ```

3. 在 `config.yaml` 的 `server` 下，把 `external_storage_dirs: []` 改成 `external_storage_dirs: ["/app/archive"]`。启动后，在「导出」页面底部打开「存储管理」，点击「转移到 HDD」。在「目标目录（绝对路径）」填入容器内的 `/app/archive`，勾选要转移的分类，再点「确认转移」。归档目录需要单独备份。

## 3. 启动应用

**在飞牛的 Docker 界面操作**

1. 在飞牛应用中心安装并打开「Docker」。
2. 进入「Compose」，点「新增项目」，项目名填 `docket-cut`。把项目目录设为解压后的 `docket-cut` 目录，使用该目录现有的 `docker-compose.yml`。同一目录的 `config.yaml`、`.env` 和文件夹会一起使用。
3. 点启动或部署，等待镜像拉取完成。在「容器」列表里确认应用容器正在运行，默认名为 `docket-cut-app-1`。需要 Intel 硬件编码时，可在 Compose 的 `app` 下加入安装包里 `docker-compose.qsv.yml` 中的 `devices` 设置。有可用显卡时应用会自检，没有时会使用软件编码。

**用终端安装或在 Linux 上试用**

在解压目录里执行以下两行。如果有 Intel 显卡，脚本会自动添加设备映射。

```sh
./scripts/compose.sh pull app
./scripts/compose.sh up -d app
```

在应用编辑页打开「预览设置」，可以查看实际编码方式和数据目录自检。如果提示密码哈希无效，回到第 2 节重新粘贴，再从 Docker 界面重启容器。

## 4. 在安卓 Chrome 登录和试剪

手机与 NAS 在同一个网络时，在 Chrome 输入 `http://飞牛的局域网地址:8080`，把文字部分换成飞牛的 IP 地址。在 Linux 电脑上试用时可以打开 `http://127.0.0.1:8080`。用用户名 `admin` 和第 2 节设定的**原密码**登录。应用重启后需要重新登录。

1. 新建一个项目，进入编辑页。
2. 在「素材」里打开 NAS 文件夹，勾选视频并点「导入选中」。等素材在素材库中就绪后，点「追加到末尾」加入时间线。
3. 移动时间线并分割一次，再按「撤销」。
4. 在「导出」里开始导出，等完成后播放成片，检查画面与声音。

在「预览设置」的「数据目录自检」里确认「保存成片和素材」可用。应用内永久删除需要数据盘能创建仅应用可访问的隔离目录。若当前挂载无法做到，删除回执会显示实际文件位置（相对于数据目录，例如 `export/1.mp4`）。请在飞牛文件管理中先核对文件和画面，再手工清理。成片在应用中改名后，磁盘文件名仍可能是编号。

普通 HTTP 提示条可以按「关闭」，浏览器会记住这个选择。添加到桌面和断网页面需要 HTTPS。用下一节的 HTTPS 地址登录后，在 Chrome 右上角点「⋮」→「添加到主屏幕」或「安装应用」。

## 5. 用 HTTPS 访问

优先用现有异地组网工具提供的 **HTTPS 访问**。例如，在飞牛和手机上登录同一个 Tailscale 网络后，在网络管理页开启 MagicDNS 和 HTTPS 证书。在飞牛终端运行 `tailscale serve --bg http://127.0.0.1:8080`，将输出的 HTTPS 地址填进手机 Chrome。保持访问范围为你自己的组网设备。

如果组网工具没有 HTTPS，可以在 NAS 的反向代理中创建 HTTPS 入口，转发到 `http://127.0.0.1:8080`。选择手机 Chrome 信任且匹配域名的证书，打开 WebSocket 转发并保留访问的 Host。如果工具会改写 Host，把完整来源（如 `https://nas.example.net`）填入 `config.yaml` 的 `server.cors_allowed_origins`，保存后重启应用。

## 6. 备份与恢复

备份前请等导入、导出结束。脚本先检查配置文件路径，再估算大小并检查目标磁盘空间。开始备份后，应用在数据库检查和文件复制期间不能使用。备份是未压缩的 `.tar`。按每秒写入 50 MB 估算，100 GB 约需 35 分钟，另加数据库检查时间。机械盘或网络盘较慢时请留出更长的时间。脚本会启动原先运行的应用，等待健康检查通过后再显示「备份已保存」。应用退出或 90 秒内未恢复时，脚本会提示保留归档并手动恢复。若提示另一个 Docker 项目正在使用同一份数据，先在飞牛 Docker 中停止那个项目。若终端中断后应用仍未恢复，等该目录的备份全部结束，再在飞牛 Docker 启动原应用。

在安装目录的终端运行，文件名可改。应用账号需要能读取整个数据目录，且能在其中写入锁文件。开启 `root_squash` 的 NFS 也使用应用账号读取数据。建议先保存到应用数据目录外的 NAS 本地卷，卷需要支持硬链接。成功后可将备份复制到外接盘或网络盘。

```sh
./scripts/backup.sh backup-2026-12-01.tar
```

备份含配置、项目、上传的原片和成片。若数据目录有符号链接或特殊文件，脚本会提示并保留现场。NAS 原片共享文件夹和机械盘归档目录需要另行备份。

恢复时使用一个**全新目录**。原来的数据和配置可用于回退。

```sh
./scripts/restore.sh backup-2026-12-01.tar 恢复数据
```

在飞牛 Docker 界面停止应用，再把安装目录 `.env` 中的 `DOCKET_CONFIG_FILE` 和 `DOCKET_DATA_DIR` 改成恢复出的 `config.yaml` 和 `data` 的绝对路径。保留媒体及归档位置。重新部署项目，使用备份时的原密码登录并检查项目与成片。

旧备份可能带有中断任务留下的暂存副本。若项目还在使用其中的文件，请先在素材列表重新关联到永久原片，检查时间线及成片能正常播放，再停止应用。需要核对被保留的旧副本时，在飞牛文件管理中开启「显示隐藏文件」，只看数据目录下以 `.import-` 开头的文件夹，以及 `export-staging` 里的任务子目录。把已确认另有原件、内容一致且项目已不再使用的副本移到单独的核对目录，重启并检查项目。项目数据、`uploads`、`export` 和 NAS 原片目录请按原位置保管。

## 7. 升级与回退

**从以前的安装升级**

1. 保留旧安装目录、配置和镜像。按第 1 节下载新版安装包并解压到另一个目录。在新版目录的 `.env` 里填 `COMPOSE_PROJECT_NAME=docket-cut-rc1`，使用独立项目名。按第 3 节拉取新版镜像。
2. 等旧版任务结束。在飞牛 Docker 界面停止旧项目，或在旧目录执行 `docker compose stop app`。旧版默认将项目数据存放在自己的 `data` 文件夹。
3. 在**新版目录**运行下面两行，把示例路径换成原安装的实际路径。

   ```sh
   DOCKET_CONFIG_FILE='/vol1/旧版剪辑/config.yaml' DOCKET_DATA_DIR='/vol1/旧版剪辑/data' \
     ./scripts/backup.sh 升级前备份.tar
   ./scripts/restore.sh 升级前备份.tar rc1-数据副本
   ```

4. 在新版 `.env` 中把配置和数据路径指向恢复出来的副本，媒体目录可继续使用原位置。核对旧配置里的媒体目录和归档是否仍与新版挂载一致。
5. 以 `docket-cut-rc1` 为项目名按第 3 节部署并登录。检查项目和成片后，保留升级前备份及旧目录。若「已导出」提示成片已移走或更换，可在飞牛文件管理中核对实际文件。

**回退**

在飞牛 Docker 界面停止新版项目并启动旧项目，或者在新版目录运行 `./scripts/compose.sh stop app`，回到旧目录运行 `docker compose up -d --no-build app`。旧版仍使用原来的配置及数据。新版试用期间的编辑保存在新版数据副本中，可在再次启动新版时查看。
