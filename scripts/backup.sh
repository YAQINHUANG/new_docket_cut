#!/bin/sh
set -eu

if [ "$#" -ne 1 ]; then
    echo '用法：./scripts/backup.sh 要保存的备份文件.tar' >&2
    exit 1
fi
compose=$(cd "$(dirname "$0")" && pwd)/compose.sh
parent=$(cd "$(dirname "$1")" && pwd)
destination=$parent/$(basename "$1")
if [ -e "$destination" ] || [ -L "$destination" ]; then
    echo '备份文件已存在，请换一个文件名。' >&2
    exit 1
fi

umask 077
control=$(mktemp -d)
temporary=
running=
locker=
connected=
cleanup() {
    result=$?
    trap - 0
    if [ -n "$temporary" ]; then rm -f -- "$temporary"; fi
    if [ -n "$running" ] && ! "$compose" start app; then
        echo '应用未能重新启动，请在飞牛 Docker 中检查运行状态。' >&2
        result=1
    fi
    if [ -n "$locker" ]; then
        if [ -z "$connected" ]; then kill "$locker" 2>/dev/null || true; fi
        exec 9>&-
        if ! wait "$locker"; then result=1; fi
    fi
    rm -f -- "$control/hold" "$control/size"
    rmdir "$control"
    exit "$result"
}
trap cleanup 0
trap 'exit 1' HUP INT TERM

# 由一次性容器锁住 Compose 实际挂载的目录。归档及服务恢复结束后关闭输入，容器随 EOF 退出。
mkfifo "$control/hold"
"$compose" run --no-deps --rm -T --user 0 --entrypoint /bin/sh app -ec '
    if [ ! -f /app/config.yaml ] || [ -L /app/config.yaml ]; then
        echo "请检查配置文件路径，备份需要一个普通的 config.yaml 文件。" >&2
        exit 1
    fi
    exec 8< /app/data
    if ! flock -n 8; then
        echo "这个数据目录已有备份正在进行，请等备份完成后重试。" >&2
        exit 1
    fi
    sizes=$(du -sb /app/config.yaml /app/data)
    entries=$(find /app/data -printf . | wc -c)
    printf "%s\n" "$sizes" | awk -v entries="$entries" "{ bytes += \$1 } END { printf \"%.0f\n\", bytes + (entries + 2) * 4096 }"
    cat >/dev/null
' > "$control/size" < "$control/hold" &
locker=$!
exec 9> "$control/hold"
connected=1
while ! IFS= read -r estimated < "$control/size"; do
    if ! kill -0 "$locker" 2>/dev/null; then exit 1; fi
    sleep 0.1
done
check_backup_lock() {
    if ! kill -0 "$locker" 2>/dev/null; then
        echo '备份已中断，无法继续持有数据目录锁。请重试。' >&2
        exit 1
    fi
}
check_backup_lock
space=$(df -B1 --output=avail "$parent")
available=$(printf '%s\n' "$space" | awk 'END {print $1}')
if [ "$available" -lt "$estimated" ]; then
    echo "备份位置剩余空间不足。预计需要 $estimated 字节，可用 $available 字节。" >&2
    exit 1
fi
printf '预计写入约 %s MiB，备份期间无法使用应用。\n' "$(( (estimated + 1048575) / 1048576 ))"

temporary=$(mktemp "$parent/.docket-backup.XXXXXX")
running_containers=$("$compose" ps -q --status running app)
for container in $running_containers; do
    oneoff=$(docker inspect -f '{{index .Config.Labels "com.docker.compose.oneoff"}}' "$container")
    if [ "$oneoff" != True ]; then
        running=1
        break
    fi
done
if [ -n "$running" ]; then
    "$compose" stop app
fi

# 应用已停止。数据库、事务日志和关联文件都在同一停止点打包。
"$compose" run --no-deps --rm -T --user 0 --entrypoint /bin/sh app -ec '
    unsupported=$(find /app/data ! -type d ! -type f -print -quit)
    if [ ! -f /app/config.yaml ] || [ -L /app/config.yaml ] || [ -n "$unsupported" ]; then
        echo "备份目录中有符号链接或特殊文件，无法生成可恢复的备份。" >&2
        exit 1
    fi
    if [ ! -f /app/data/app.db ] || [ "$(sqlite3 -readonly /app/data/app.db "PRAGMA integrity_check;")" != ok ]; then
        echo "没有找到可用的项目数据库，请先安装并启动应用。" >&2
        exit 1
    fi
    tar --xattrs --xattrs-include=user.new_docket_cut.staging -cf - -C / \
        --exclude="*/.docket-backup.*" app/config.yaml app/data
' > "$temporary"
check_backup_lock
if ! ln -T -- "$temporary" "$destination"; then
    echo '无法保存备份，请检查目标目录权限或换一个文件名。' >&2
    exit 1
fi
echo '备份已保存。'
