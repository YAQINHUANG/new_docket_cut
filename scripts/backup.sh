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
restore_service=
locker=
connected=
lock_container=ndc-backup-$(basename "$control")
archive_saved=
backup_lock_held() {
    kill -0 "$locker" 2>/dev/null &&
        [ "$(docker inspect -f '{{.State.Running}}' "$lock_container" 2>/dev/null)" = true ]
}
wait_for_app_health() {
    for attempt in $(seq 1 90); do
        backup_lock_held || return 1
        state=$(docker inspect -f '{{.State.Status}} {{if .State.Health}}{{.State.Health.Status}}{{end}}' "$running" 2>/dev/null) || return 1
        case "$state" in
            'running healthy') return 0 ;;
            'running starting'|'running unhealthy') sleep 1 ;;
            *) return 1 ;;
        esac
    done
    return 1
}
cleanup() {
    result=$?
    # Complete service recovery and lock release even if the terminal goes away.
    trap '' HUP INT TERM
    trap - 0
    if [ -n "$temporary" ]; then rm -f -- "$temporary"; fi
    if [ -n "$restore_service" ]; then
        if ! backup_lock_held || ! docker start "$running" >/dev/null || ! wait_for_app_health; then
            echo '应用需要手动恢复。请等同一数据目录的备份全部结束，再到飞牛 Docker 启动原应用。' >&2
            result=1
        fi
    fi
    if [ -n "$locker" ]; then
        if [ -z "$connected" ]; then kill "$locker" 2>/dev/null || true; fi
        exec 9>&-
        if ! wait "$locker"; then result=1; fi
    fi
    rm -f -- "$control/hold" "$control/size" "$control/config.yaml"
    rmdir "$control"
    if [ -n "$archive_saved" ]; then
        if [ "$result" -eq 0 ]; then
            echo '备份已保存。'
        else
            echo '备份文件已保留，可以用于恢复。请按上面的提示检查应用。' >&2
        fi
    fi
    exit "$result"
}
trap cleanup 0
trap 'exit 1' HUP INT TERM

# 由一次性容器锁住 Compose 实际挂载的目录。归档及服务恢复结束后关闭输入，容器随 EOF 退出。
mkfifo "$control/hold"
"$compose" run --name "$lock_container" --no-deps --rm -T --user 0 --entrypoint /bin/sh app -ec '
    if [ ! -f /app/config.yaml ] || [ -L /app/config.yaml ]; then
        echo "请检查配置文件路径，备份需要一个普通的 config.yaml 文件。" >&2
        exit 1
    fi
    umask 077
    as_app=/usr/local/bin/docket-entrypoint
    for lock in /app/data/.docket-backup.lock /app/data/.docket-write.lock; do
        if ! "$as_app" /bin/sh -ec '"'"'[ ! -L "$1" ] && : 8<> "$1"'"'"' docket-backup "$lock" 2>/dev/null &&
           [ ! -L "$lock" ] && [ -f "$lock" ] && [ "$(stat -c %u "$lock")" = 0 ]; then
            # Keep the inode of locks left by earlier images.
            chown -h app:app "$lock"
        fi
    done
    # Snapshot the mounted config on the container filesystem, including
    # mounts where NFS root_squash makes the file readable only by app.
    staged=/tmp/docket-backup-config/app
    install -d -m 0700 -o app -g app "${staged%/app}" "$staged"
    if ! install -m 0400 -o app -g app /app/config.yaml "$staged/config.yaml" 2>/dev/null; then
        "$as_app" /bin/cat /app/config.yaml > "$staged/config.yaml"
        chown app:app "$staged/config.yaml"
        chmod 0400 "$staged/config.yaml"
    fi
    exec "$as_app" /bin/sh -ec "$1" docket-backup "$(stat -c %s "$staged/config.yaml")"
' docket-backup '
    lock=/app/data/.docket-backup.lock
    if [ -L "$lock" ]; then
        echo "请核对数据目录中的备份锁文件。" >&2
        exit 1
    fi
    exec 8<> "$lock"
    flock -n -E 42 8 || {
        if [ "$?" -eq 42 ]; then
            echo "这个数据目录已有备份正在进行，请等备份完成后重试。" >&2
        else
            echo "数据目录暂时无法加备份锁，请检查挂载权限。" >&2
        fi
        exit 1
    }
    sizes=$(du -sb /app/data)
    entries=$(find /app/data -printf . | wc -c)
    printf "%s\n" "$sizes" | awk -v config_bytes="$1" -v entries="$entries" \
        "{ bytes += \$1 } END { printf \"%.0f %s\n\", config_bytes + bytes + (entries + 2) * 4096, config_bytes }"
    cat >/dev/null
' > "$control/size" < "$control/hold" &
locker=$!
exec 9> "$control/hold"
connected=1
while ! read -r estimated config_bytes < "$control/size"; do
    if ! kill -0 "$locker" 2>/dev/null; then exit 1; fi
    sleep 0.1
done
check_backup_lock() {
    if ! backup_lock_held; then
        echo '备份已中断，无法继续持有数据目录锁。请重试。' >&2
        exit 1
    fi
}
check_backup_lock
data_mount() {
    docker inspect -f '{{range .Mounts}}{{if eq .Destination "/app/data"}}{{.Source}}{{end}}{{end}}' "$1"
}
config_mount() {
    docker inspect -f '{{range .Mounts}}{{if eq .Destination "/app/config.yaml"}}{{.Source}}{{end}}{{end}}' "$1"
}
data_source=$(data_mount "$lock_container")
if [ -z "$data_source" ]; then
    echo '无法核对应用的数据目录。请检查 Docker 挂载设置。' >&2
    exit 1
fi
config_source=$(config_mount "$lock_container")
if [ -z "$config_source" ]; then
    echo '无法核对应用的配置文件，请检查 Docker 挂载设置。' >&2
    exit 1
fi
project=$(docker inspect -f '{{index .Config.Labels "com.docker.compose.project"}}' "$lock_container")
installed_containers=$(docker ps -aq --no-trunc --filter label=com.docker.compose.service=app)
stopped_current=
stopped_current_matches=
stopped_other=
stopped_other_matches=
for container in $installed_containers; do
    oneoff=$(docker inspect -f '{{index .Config.Labels "com.docker.compose.oneoff"}}' "$container")
    [ "$oneoff" != True ] || continue
    other_data=$(data_mount "$container")
    if [ "$other_data" = "$data_source" ] || [ "$other_data" -ef "$data_source" ]; then
        other_project=$(docker inspect -f '{{index .Config.Labels "com.docker.compose.project"}}' "$container")
        active=$(docker inspect -f '{{.State.Running}}' "$container")
        if [ "$other_project" != "$project" ] && [ "$active" = true ]; then
            echo '另一个应用正在使用这个数据目录。请在飞牛 Docker 停止该应用，再重新备份。' >&2
            exit 1
        fi
        installed_config=$(config_mount "$container")
        matching_config=
        if [ "$installed_config" = "$config_source" ] || [ "$installed_config" -ef "$config_source" ]; then
            matching_config=1
        fi
        if [ "$active" = true ]; then
            if [ -z "$matching_config" ]; then
                echo '备份配置与原应用不同。请使用原应用的配置文件路径。' >&2
                exit 1
            fi
            running=$container
        elif [ "$other_project" = "$project" ]; then
            stopped_current=1
            if [ -n "$matching_config" ]; then stopped_current_matches=1; fi
        else
            stopped_other=1
            if [ -n "$matching_config" ]; then stopped_other_matches=1; fi
        fi
    fi
done
check_backup_lock
if [ -n "$running" ]; then
    # Capture the config loaded by this instance before it stops. Later
    # edits of the bind mount should not change the captured credentials.
    docker exec --user 0 "$running" /bin/sh -ec '
        if [ -f /run/docket-cut/config.yaml ]; then
            exec cat /run/docket-cut/config.yaml
        fi
        cat /app/config.yaml 2>/dev/null ||
            /usr/local/bin/docket-entrypoint /bin/cat /app/config.yaml
    ' > "$control/config.yaml"
    docker exec -i --user 0 "$lock_container" /bin/sh -ec '
        cat > /tmp/docket-backup-config/app/config.yaml
    ' < "$control/config.yaml"
    estimated=$((estimated - config_bytes + $(stat -c %s "$control/config.yaml")))
elif { [ -n "$stopped_current" ] && [ -z "$stopped_current_matches" ]; } ||
     { [ -z "$stopped_current" ] && [ -n "$stopped_other" ] && [ -z "$stopped_other_matches" ]; }; then
    echo '备份配置与原应用不同。请使用原应用的配置文件路径。' >&2
    exit 1
fi

space=$(df -B1 --output=avail "$parent")
available=$(printf '%s\n' "$space" | awk 'END {print $1}')
if [ "$available" -lt "$estimated" ]; then
    echo "备份位置剩余空间不足。预计需要 $estimated 字节，可用 $available 字节。" >&2
    exit 1
fi
printf '预计写入约 %s MiB，备份期间无法使用应用。\n' "$(( (estimated + 1048575) / 1048576 ))"
temporary=$(mktemp "$parent/.docket-backup.XXXXXX")
check_backup_lock
if [ -n "$running" ]; then
    restore_service=1
    docker stop "$running" >/dev/null
fi

# 应用已停止。数据库、事务日志和关联文件都在同一停止点打包。
docker exec --user 0 "$lock_container" /usr/local/bin/docket-entrypoint /bin/sh -ec '
    lock=/app/data/.docket-write.lock
    if [ -L "$lock" ]; then
        echo "请核对数据目录中的应用锁文件。" >&2
        exit 1
    fi
    exec 7<> "$lock"
    if ! flock -n 7; then
        echo "数据目录仍在使用。请停止占用该目录的应用，再重新备份。" >&2
        exit 1
    fi
    unsupported=$(find /app/data ! -type d ! -type f -print -quit)
    if [ -n "$unsupported" ]; then
        echo "备份目录中有符号链接或特殊文件，无法生成可恢复的备份。" >&2
        exit 1
    fi
    # 项目数据警告走 stderr，归档仍可写入 stdout。
    /usr/local/bin/docket-verify-backup-db /app/data/app.db
    tar --xattrs --xattrs-include=user.new_docket_cut.staging -cf - \
        --exclude="*/.docket-backup.*" --exclude="app/data/.docket-backup.lock" \
        --exclude="app/data/.docket-write.lock" -C /tmp/docket-backup-config app/config.yaml -C / app/data
' > "$temporary"
check_backup_lock
if ! ln -T -- "$temporary" "$destination"; then
    echo '无法保存备份，请检查目标目录权限或换一个文件名。' >&2
    exit 1
fi
archive_saved=1
