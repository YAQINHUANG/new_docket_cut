#!/bin/sh
set -eu

if [ "$#" -ne 1 ]; then
    echo '用法：./scripts/backup.sh 要保存的备份文件.tar.gz' >&2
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
    if [ -L /app/config.yaml ] || [ -n "$unsupported" ]; then
        echo "备份目录中有符号链接或特殊文件，无法生成可恢复的备份。" >&2
        exit 1
    fi
    if [ ! -f /app/data/app.db ] || [ "$(sqlite3 -readonly /app/data/app.db "PRAGMA integrity_check;")" != ok ]; then
        echo "没有找到可用的项目数据库，请先安装并启动应用。" >&2
        exit 1
    fi
    tar --xattrs --xattrs-include=user.new_docket_cut.staging -czf - -C / \
        --exclude="*/.docket-backup.*" app/config.yaml app/data
' > "$temporary"
if ! ln -T -- "$temporary" "$destination"; then
    echo '无法保存备份，请检查目标目录权限或换一个文件名。' >&2
    exit 1
fi
echo '备份已保存。'
