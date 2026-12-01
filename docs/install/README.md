# 飞牛 NAS 安装与试用 v1.0.0-rc1

## 1. 准备源码和文件夹

在飞牛应用中心安装 **Docker**。在文件管理中建一个单独的应用文件夹，解压你拿到的源码包。进入目录后，应当能看到 `docker-compose.yml`、`Dockerfile` 和 `config.example.yaml`。本版镜像在 Intel / AMD 64 位的飞牛 NAS 上构建。

在飞牛的终端中进入这个目录。以下命令都在同一个目录内执行。首次构建会下载依赖，需要 NAS 能联网。

```sh
mkdir -p media data
cp config.example.yaml config.yaml
./scripts/compose.sh build
```

- `media` 放要从 NAS 导入的原始视频。应用只读这个文件夹。
- `data` 放项目、手机上传的原片、预览文件和导出的成片。请使用飞牛本机的存储空间，留出可写空间。安装时会将这个文件夹的权限交给应用。
- 如果片库已在另一个飞牛共享文件夹，可以在当前目录创建 `.env`，填入真实路径。数据盘也可以这样指定。应用能读取的原片须允许 NAS 上的容器用户访问，已有共享目录的权限由你在飞牛文件管理中设置。

```dotenv
DOCKET_MEDIA_DIR='/vol1/我的视频'
DOCKET_DATA_DIR='/vol1/剪辑应用数据'
```

## 2. 设置密码并启动

运行下面这一行。看到提示后输入自己选的登录密码，输入时屏幕不会显示字符。按回车后复制输出的一整行哈希。

```sh
docker run --rm -it docket-cut:v1.0.0-rc1 /app/hashpw
```

用文本编辑器打开 `config.yaml`。把 `password_hash:` 后**引号里面**的占位文字换成刚才复制的整行，保留两侧引号。用户名默认填写 `admin`。配置里保持 `data_dir: "./data"` 和媒体目录 `"./media"`。如果用了上面的 `.env`，Docker 会把真实文件夹挂到这些位置。保存配置后执行：

```sh
./scripts/compose.sh up -d
```

在飞牛 Docker 的容器列表里可看应用状态。启动提示密码哈希无效时，重新按本节生成和粘贴，再运行 `./scripts/compose.sh restart app`。编码方式由启动时的测试决定，无可用显卡时自动使用软件编码。在编辑页打开「预览设置」，可以查看普通导出、4K 导出和预览代理各自采用的编码方式。

## 3. 在安卓 Chrome 登录和试剪

手机与 NAS 在同一个网络时，在 Chrome 输入 `http://飞牛的局域网地址:8080`，把文字部分换成飞牛显示的 IP 地址。用配置中的用户名和刚才输入的**原密码**登录。应用重启后需要重新登录。

1. 新建一个项目，进入编辑页。
2. 在「素材」里打开 NAS 文件夹，选择视频并导入。等素材就绪后，把它加入时间线。
3. 移动时间线并试着分割一次，再按「撤销」。
4. 在「导出」里开始导出，等完成后播放成片，检查画面与声音。

使用第 4 节的 HTTPS 地址登录后，在 Chrome 右上角点「⋮」→「添加到主屏幕」或「安装应用」。之后可以从桌面图标进入。通过普通 HTTP 打开会看到安全连接提示，添加到桌面和断网页面需要 HTTPS。

## 4. 用 HTTPS 访问

优先用你已经在使用的异地组网工具提供的 **HTTPS 访问**。例如，已在飞牛和手机上登录同一个 Tailscale 网络时，可以在网络管理页开启 MagicDNS 和 HTTPS 证书，再在飞牛终端运行 `tailscale serve --bg http://127.0.0.1:8080`。把它显示的 HTTPS 地址填进手机 Chrome，保持访问范围为自己的组网设备。

如果现有组网工具没有 HTTPS，可以在 NAS 的反向代理中建一个 HTTPS 入口，指向 `http://127.0.0.1:8080`。使用手机 Chrome 信任且匹配域名的证书，并打开 WebSocket 转发。反代应保留浏览器访问的 Host。如果工具会改写 Host，就把手机使用的完整来源（如 `https://nas.example.net`）加进 `config.yaml` 的 `server.cors_allowed_origins`，保存并重启应用。在手机打开网址时，Chrome 应显示连接安全。

## 5. 备份与恢复

备份前先让导入、导出结束。备份会短暂停止应用，检查数据库并保存配置、项目、上传的原片和成片，然后重新启动原来运行中的应用。数据目录里如果有符号链接或特殊文件，脚本会报错并且不会留下备份包。把备份放在数据文件夹外，定期复制到另一块盘。NAS 原始素材目录以及手动移到外部存储的文件需要另外备份。

```sh
./scripts/backup.sh backup-2026-12-01.tar.gz
```

恢复时用脚本生成一个**全新目录**。先保留当前目录和配置，以便切回。

```sh
./scripts/restore.sh backup-2026-12-01.tar.gz 恢复数据
./scripts/compose.sh stop app
```

在 `.env` 中为 `DOCKET_CONFIG_FILE` 填入恢复目录里的 `config.yaml` 路径，为 `DOCKET_DATA_DIR` 填入同目录里的 `data` 路径。保留原媒体目录设置。运行 `./scripts/compose.sh up -d`，用备份时的原密码登录，检查项目和成片。

## 6. 升级与回退

**从已安装的旧版升级到 RC1**

1. 保留旧版目录、配置和镜像。把 RC1 解压到另一个目录，在新目录执行 `./scripts/compose.sh build`。在新目录的 `.env` 中填写 `COMPOSE_PROJECT_NAME=docket-cut-rc1`，让新旧安装使用不同的项目名。
2. 等旧版任务结束，在**旧目录**执行 `docker compose stop app`。确认旧版停止后，在 **RC1 目录**运行下面两条命令。把示例中的旧版路径换成飞牛上实际的绝对路径。旧版默认使用自己目录中的 `config.yaml` 和 `data`。

   ```sh
   DOCKET_CONFIG_FILE='/vol1/旧版剪辑/config.yaml' DOCKET_DATA_DIR='/vol1/旧版剪辑/data' \
     ./scripts/backup.sh 升级前备份.tar.gz
   ./scripts/restore.sh 升级前备份.tar.gz rc1-数据副本
   ```

3. 在 RC1 的 `.env` 中填写实际路径。媒体目录可继续指向原来的素材库，配置和数据指向上一步恢复出来的副本。

   ```dotenv
   COMPOSE_PROJECT_NAME=docket-cut-rc1
   DOCKET_CONFIG_FILE='/vol1/RC1/rc1-数据副本/config.yaml'
   DOCKET_DATA_DIR='/vol1/RC1/rc1-数据副本/data'
   DOCKET_MEDIA_DIR='/vol1/旧版剪辑/media'
   ```

4. 核对恢复后的配置，用 `./scripts/compose.sh up -d --no-build app` 启动 RC1。登录检查项目和成片。升级前的备份和旧版目录保留到试用结束。

如果「已导出」提示成片已移走或更换，或者提示「成片内容待核对」，请在飞牛的文件管理中打开文件核对。应用会保留历史记录和现有文件。没有保存文件归属的旧成片仍可播放和改名。如需删除，请先在飞牛的文件管理中核对实际文件，再手动处理。

**回退到旧版**

在 RC1 目录执行 `./scripts/compose.sh stop app`。回到旧目录，执行 `docker compose up -d --no-build app`。旧版会使用自己的 `./data` 和 `config.yaml`，看到的是升级前的数据。RC1 期间的编辑保存在 RC1 的数据副本中，再次启动 RC1 才能看到。如果需要恢复旧数据备份，先恢复到另一个目录，再停止旧版并把恢复后的 `data` 和 `config.yaml` 放到旧 Compose 使用的位置，原文件先保留一份。
