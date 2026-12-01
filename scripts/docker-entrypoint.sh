#!/bin/sh
set -eu

if [ "$(id -u)" != 0 ]; then
    exec "$@"
fi

as_app() {
    setpriv --reuid=app --regid=app --init-groups --no-new-privs -- "$@"
}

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

    # A root-squashed NFS share can be writable to app even when container
    # root cannot open it. Only initialize ownership for a new local mount.
    if ! as_app /bin/sh -ec 'test -w /app/data && test -x /app/data'; then
        mkdir -p /app/data
        chown app:app /app/data
    fi
    lock=/app/data/.docket-write.lock
    if ! as_app /bin/sh -ec '[ ! -L "$1" ] && : 7<> "$1"' docket-entrypoint "$lock" 2>/dev/null &&
       [ ! -L "$lock" ] && [ -f "$lock" ] && [ "$(stat -c %u "$lock")" = 0 ]; then
        # Previous images created the regular lock as root. Keep its inode
        # so it still coordinates with any backup holding the open lock.
        chown -h app:app "$lock"
    fi
    config=${CONFIG:-/app/config.yaml}
    if [ ! -f "$config" ]; then
        echo '找不到配置文件，请按安装说明创建 config.yaml。' >&2
        exit 1
    fi
    install -d -m 0750 -o root -g app /run/docket-cut
    install -m 0400 -o app -g app "$config" /run/docket-cut/config.yaml
    # Each start has its own health marker, even if another app serves the
    # same URL from a shared network.
    DOCKET_HEALTH_INSTANCE=$(od -An -v -tx1 -N16 /dev/urandom | tr -d ' \n')
    test "${#DOCKET_HEALTH_INSTANCE}" -eq 32
    (umask 027; printf '%s\n' "$DOCKET_HEALTH_INSTANCE" > /run/docket-cut/health-instance)
    chgrp app /run/docket-cut/health-instance
    export DOCKET_HEALTH_INSTANCE
    export CONFIG=/run/docket-cut/config.yaml
    exec setpriv --reuid=app --regid=app --init-groups --no-new-privs -- /bin/sh -ec '
        lock=/app/data/.docket-write.lock
        if [ -L "$lock" ]; then
            echo "请核对数据目录中的应用锁文件。" >&2
            exit 1
        fi
        # Keep the shared lock across exec to coordinate with stopped backups.
        exec 7<> "$lock"
        if ! flock -s -n 7; then
            echo "数据目录正在备份，请等备份结束后再启动应用。" >&2
            exit 1
        fi
        exec "$@"
    ' docket-entrypoint "$@"
fi

exec setpriv --reuid=app --regid=app --init-groups --no-new-privs -- "$@"
