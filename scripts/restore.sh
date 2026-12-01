#!/bin/sh
set -eu

if [ "$#" -ne 2 ] || [ ! -f "$1" ]; then
    echo '用法：./scripts/restore.sh 备份文件.tar.gz 全新目录' >&2
    exit 1
fi
compose=$(cd "$(dirname "$0")" && pwd)/compose.sh
parent=$(cd "$(dirname "$2")" && pwd)
destination=$parent/$(basename "$2")
if [ -e "$destination" ] || [ -L "$destination" ]; then
    echo '恢复目录已存在，请填写一个新的目录名。' >&2
    exit 1
fi

umask 077
stage=$(mktemp -d "$parent/.docket-restore.XXXXXX")
trap 'rm -rf -- "$stage"' 0
trap 'exit 1' HUP INT TERM
image=$("$compose" config --images)

# 只挂载本次恢复的全新目录。归档校验通过后才移动到指定位置。
docker run --rm --pull never --network none --read-only -i --user 0 \
    --volume "$stage:/restore" --entrypoint /bin/sh "$image" -ec '
        cleanup_failed_restore() {
            result=$?
            trap - 0
            if [ "$result" -ne 0 ]; then
                find /restore -mindepth 1 -delete
            fi
            exit "$result"
        }
        trap cleanup_failed_restore 0
        tar --xattrs --xattrs-include=user.new_docket_cut.staging \
            -xzf - -C /restore --strip-components=1 --no-same-owner \
            --no-same-permissions --keep-old-files app/config.yaml app/data
        unsupported=$(find /restore ! -type d ! -type f -print -quit)
        if [ -n "$unsupported" ]; then
            echo "备份包含符号链接或特殊文件，无法恢复。" >&2
            exit 1
        fi
        if [ ! -f /restore/config.yaml ] ||
           [ ! -f /restore/data/app.db ] || [ "$(sqlite3 -readonly /restore/data/app.db "PRAGMA integrity_check;")" != ok ]; then
            echo "备份缺少配置或项目数据库校验失败。" >&2
            exit 1
        fi
        chown -R app:app /restore/data
        chown "$(stat -c %u:%g /restore)" /restore/config.yaml
        chmod 600 /restore/config.yaml
    ' < "$1"

mv -T --no-clobber -- "$stage" "$destination"
if [ -d "$stage" ]; then
    echo '恢复目录已存在，请填写一个新的目录名。' >&2
    exit 1
fi
echo '已恢复到新目录，可按安装说明切换到恢复后的数据。'
