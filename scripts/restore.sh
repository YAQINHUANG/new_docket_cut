#!/bin/sh
set -eu

if [ "$#" -ne 2 ] || [ ! -f "$1" ]; then
    echo '用法：./scripts/restore.sh 备份文件.tar 全新目录' >&2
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
verify_dir=
verify_writer=
cleanup() {
    if [ -n "$verify_writer" ]; then
        kill "$verify_writer" 2>/dev/null || true
        wait "$verify_writer" 2>/dev/null || true
    fi
    if [ -n "$verify_dir" ]; then
        rm -f -- "$verify_dir/database"
        rmdir "$verify_dir"
    fi
    rm -rf -- "$stage"
}
trap cleanup 0
trap 'exit 1' HUP INT TERM
image=$("$compose" config --images)

unpack_archive='
    tar --xattrs --xattrs-include=user.new_docket_cut.staging \
        -xf - -C "$1" --strip-components=1 --no-same-owner \
        --no-same-permissions --keep-old-files app/config.yaml app/data
    unsupported=$(find "$1" ! -type d ! -type f -print -quit)
    if [ -n "$unsupported" ]; then
        echo "备份包含符号链接或特殊文件，无法恢复。" >&2
        exit 1
    fi
    if [ ! -f "$1/config.yaml" ] || [ ! -f "$1/data/app.db" ]; then
        echo "备份缺少配置或项目数据库。" >&2
        exit 1
    fi
'
if [ "$(id -u)" -eq 1000 ] && [ "$(stat -f -c %t "$stage")" = 6969 ]; then
    # On a private root-squashed NFS directory Docker's root cannot even
    # bind the subdirectory. Unpack as its owner and stream only the DB
    # and any SQLite sidecars into the offline verifier.
    /bin/sh -ec "$unpack_archive" docket-restore "$stage" < "$1"
    verify_dir=$(mktemp -d)
    mkfifo "$verify_dir/database"
    (
        cd "$stage/data"
        set -- app.db
        for sidecar in app.db-wal app.db-shm; do
            if [ -f "$sidecar" ]; then set -- "$@" "$sidecar"; fi
        done
        tar -cf - "$@"
    ) > "$verify_dir/database" &
    verify_writer=$!
    verified=
    if docker run --rm --pull never --network none --read-only -i --user 0 \
        --tmpfs /verify:rw,nosuid,nodev,noexec,mode=0700 --entrypoint /bin/sh "$image" -ec '
            tar -xf - -C /verify --no-same-owner --no-same-permissions
            TMPDIR=/verify /usr/local/bin/docket-verify-backup-db /verify/app.db
        ' < "$verify_dir/database"; then
        verified=1
    fi
    if wait "$verify_writer" && [ -n "$verified" ]; then
        verify_writer=
        chmod 600 "$stage/config.yaml"
        # Docker must look up the two bind mount targets inside this new
        # directory. Grant traversal only, leaving both targets private.
        chmod 0711 "$stage"
    else
        verify_writer=
        echo '项目数据库校验失败，恢复尚未写入指定目录。' >&2
        exit 1
    fi
else
    # Only this fresh directory is writable by the restore container.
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
        /bin/sh -ec "$1" docket-restore /restore
        if ! TMPDIR=/restore /usr/local/bin/docket-verify-backup-db /restore/data/app.db 2>/dev/null; then
            echo "项目数据库校验失败，恢复尚未写入指定目录。" >&2
            exit 1
        fi
        chown -R app:app /restore/data
        chown "$(stat -c %u:%g /restore)" /restore/config.yaml
        chmod 600 /restore/config.yaml
        ' docket-restore "$unpack_archive" < "$1"
fi

mv -T --no-clobber -- "$stage" "$destination"
if [ -d "$stage" ]; then
    echo '恢复目录已存在，请填写一个新的目录名。' >&2
    exit 1
fi
echo '已恢复到新目录，可按安装说明切换到恢复后的数据。'
