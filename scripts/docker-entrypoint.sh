#!/bin/sh
set -eu

if [ "$(id -u)" != 0 ]; then
    exec "$@"
fi

if [ "$1" = /app/server ]; then
    for render in /dev/dri/renderD*; do
        [ -c "$render" ] || continue
        gid=$(stat -c %g "$render")
        if ! getent group "$gid" >/dev/null; then
            groupadd --gid "$gid" "render-device-$gid"
        fi
        # 只授予显卡访问；若映射显示为 root，保持原组权限并由编码器自检决定回退。
        if [ "$gid" != 0 ]; then
            usermod -aG "$gid" app
        fi
    done

    mkdir -p /app/data
    # The application holds this shared lock across exec. The backup archive
    # takes its exclusive lock so a late restart cannot write during a backup.
    exec 7<> /app/data/.docket-write.lock
    if ! flock -s -n 7; then
        echo '数据目录正在备份，请等备份结束后再启动应用。' >&2
        exit 1
    fi
    chown app:app /app/data
    config=${CONFIG:-/app/config.yaml}
    if [ ! -f "$config" ]; then
        echo '找不到配置文件，请按安装说明创建 config.yaml。' >&2
        exit 1
    fi
    install -d -m 0750 -o root -g app /run/docket-cut
    install -m 0400 -o app -g app "$config" /run/docket-cut/config.yaml
    export CONFIG=/run/docket-cut/config.yaml
fi

exec setpriv --reuid=app --regid=app --init-groups --no-new-privs -- "$@"
