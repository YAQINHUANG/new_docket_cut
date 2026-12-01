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

# 使用 Compose 解析后的挂载目录。容器已带 sqlite3，宿主机只需 Docker 和现有的脚本工具。
compose_model=$("$compose" config --format json)
inspect_backup=$(cat <<'SH'
    if [ ! -f /app/config.yaml ] || [ -L /app/config.yaml ]; then
        echo "请检查配置文件路径，备份需要一个普通的 config.yaml 文件。" >&2
        exit 1
    fi
    model=$(mktemp)
    cat > "$model"
    data_source=$(sqlite3 -bail :memory: "
        SELECT json_extract(value, '\$.source')
        FROM json_each(CAST(readfile('$model') AS TEXT), '\$.services.app.volumes')
        WHERE json_extract(value, '\$.type') = 'bind' AND json_extract(value, '\$.target') = '/app/data';
    ")
    if [ -z "$data_source" ]; then
        echo "请检查 Compose 的数据目录挂载。" >&2
        exit 1
    fi
    sizes=$(du -sb /app/config.yaml /app/data)
    entries=$(find /app/data -printf . | wc -c)
    printf '%s\n' "$sizes" | awk -v entries="$entries" '{ bytes += $1 } END { printf "%.0f\n", bytes + (entries + 2) * 4096 }'
    printf '%s\n' "$data_source"
SH
)
size_and_data_dir=$(printf '%s\n' "$compose_model" |
    "$compose" run --no-deps --rm -T --user 0 --entrypoint /bin/sh app -ec "$inspect_backup")
estimated=$(printf '%s\n' "$size_and_data_dir" | sed -n '1p')
data_dir=$(printf '%s\n' "$size_and_data_dir" | sed '1d')
if [ ! -d "$data_dir" ] || [ ! -r "$data_dir" ]; then
    echo '无法在宿主机打开应用的数据目录，请检查 Compose 的数据目录挂载。' >&2
    exit 1
fi
# 文件描述符锁住目录本身。不同路径或符号链接指向同一目录时也会互斥。
exec 9< "$data_dir"
if ! flock -n 9; then
    echo '这个数据目录已有备份正在进行，请等备份完成后重试。' >&2
    exit 1
fi
space=$(df -B1 --output=avail "$parent")
available=$(printf '%s\n' "$space" | awk 'END {print $1}')
if [ "$available" -lt "$estimated" ]; then
    echo "备份位置剩余空间不足。预计需要 $estimated 字节，可用 $available 字节。" >&2
    exit 1
fi
printf '预计写入约 %s MiB，备份期间无法使用应用。\n' "$(( (estimated + 1048575) / 1048576 ))"

umask 077
temporary=$(mktemp "$parent/.docket-backup.XXXXXX")
running=
cleanup() {
    result=$?
    trap - 0
    rm -f -- "$temporary"
    if [ -n "$running" ] && ! "$compose" start app; then
        echo '应用未能重新启动，请在飞牛 Docker 中检查运行状态。' >&2
        result=1
    fi
    exit "$result"
}
trap cleanup 0
trap 'exit 1' HUP INT TERM

running=$("$compose" ps -q --status running app)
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
if ! ln -T -- "$temporary" "$destination"; then
    echo '无法保存备份，请检查目标目录权限或换一个文件名。' >&2
    exit 1
fi
echo '备份已保存。'
