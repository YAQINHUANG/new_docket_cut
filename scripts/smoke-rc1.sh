#!/bin/sh
set -eu
source_root=$(cd "$(dirname "$0")/.." && pwd)
cd "$source_root"

umask 077
smoke_dir=$(mktemp -d)
export COMPOSE_PROJECT_NAME="docket-rc1-smoke-$$"
export DOCKET_IMAGE=${RC1_SMOKE_IMAGE:-docket-cut:v1.0.0-rc1}
export APP_HOST_PORT=${RC1_SMOKE_PORT:-18087}
export DOCKET_DATA_DIR="$smoke_dir/data"
export DOCKET_MEDIA_DIR="$smoke_dir/media"
export DOCKET_CONFIG_FILE="$smoke_dir/config.yaml"
base="http://127.0.0.1:$APP_HOST_PORT"
fixture_password="rc1-browser-fixture"

cleanup() {
    COMPOSE_PROJECT_NAME="$COMPOSE_PROJECT_NAME-peer" ./scripts/compose.sh down --timeout 15 >/dev/null 2>&1 || true
    ./scripts/compose.sh down --timeout 15 >/dev/null 2>&1 || true
    # This directory contains only generated test media and app data.
    docker run --rm --pull never --network none --user 0 --entrypoint /bin/sh \
        --volume "$smoke_dir:/fixture" "$DOCKET_IMAGE" -ec 'find /fixture -mindepth 1 -delete' >/dev/null 2>&1 || true
    rmdir "$smoke_dir" 2>/dev/null || true
}
trap cleanup 0
trap 'exit 1' HUP INT TERM

bundle=${RC1_INSTALL_BUNDLE:-"$smoke_dir/docket-cut-v1.0.0-rc1.tar.gz"}
if [ -z "${RC1_INSTALL_BUNDLE:-}" ]; then
    "$source_root/scripts/package-release.sh" v1.0.0-rc1 "$bundle"
fi
tar -xzf "$bundle" -C "$smoke_dir"
cd "$smoke_dir/docket-cut"
test "$(find . -type f | LC_ALL=C sort)" = './README.md
./config.example.yaml
./docker-compose.qsv.yml
./docker-compose.yml
./scripts/backup.sh
./scripts/compose.sh
./scripts/restore.sh'
grep -Fqx '    - "/app/media"' config.example.yaml
echo '已从发布压缩包启动安装验证。'

wait_app() {
    for count in $(seq 1 50); do
        if curl -fsS "$base/health" > "$smoke_dir/health.json" 2>/dev/null; then
            return
        fi
        sleep 1
    done
    echo 'RC1 未能启动。' >&2
    return 1
}

mkdir "$DOCKET_DATA_DIR" "$DOCKET_MEDIA_DIR"
cp config.example.yaml "$DOCKET_CONFIG_FILE"
if ./scripts/compose.sh run --no-deps --rm -T app > "$smoke_dir/placeholder.log" 2>&1; then
    echo '配置占位密码时应用应拒绝启动。' >&2
    exit 1
fi
grep -q 'auth.password_hash 无效' "$smoke_dir/placeholder.log"
hash=$(printf '%s\n' "$fixture_password" | docker run --rm -i "$DOCKET_IMAGE" /app/hashpw)
sed -i "s|REPLACE_WITH_HASH_FROM_go_run_cmd_hashpw|$hash|" "$DOCKET_CONFIG_FILE"
ffmpeg -v error -y -f lavfi -i 'testsrc2=size=320x240:rate=30:duration=4' \
    -f lavfi -i 'sine=frequency=440:duration=4' -c:v libx264 -threads:v 2 -c:a aac \
    -movflags +faststart "$DOCKET_MEDIA_DIR/rc1-source.mp4"
# The app runs as a different uid in the container, and only reads this fixture.
chmod 755 "$DOCKET_MEDIA_DIR"
chmod 644 "$DOCKET_MEDIA_DIR/rc1-source.mp4"
# Earlier images held this file as root. Reopening it as app must keep the
# same lock so the backup and the upgraded image coordinate.
docker run --rm --pull never --network none --user 0 --entrypoint /bin/sh \
    --volume "$DOCKET_DATA_DIR:/smoke-data" "$DOCKET_IMAGE" -ec '
        touch /smoke-data/.docket-write.lock
        chmod 0644 /smoke-data/.docket-write.lock
        touch /smoke-data/.docket-backup.lock
        chmod 0600 /smoke-data/.docket-backup.lock
    '

./scripts/compose.sh up -d --no-build
wait_app
node -e '
    const assert = require("node:assert/strict");
    const health = require(process.argv[1]);
    assert.equal(health.version, "v1.0.0-rc1");
    for (const key of ["encoder", "encoder_4k", "proxy_encoder"]) assert.equal(health[key], "libx264");
    assert.equal(health.data_directory.writable, true);
    assert.equal(health.data_directory.publication, true);
    assert.equal(typeof health.data_directory.xattrs, "boolean");
' "$smoke_dir/health.json"
node "$source_root/web/scripts/rc1-browser-smoke.mjs" "$base" "$fixture_password"

assert_tracks() {
    tracks=$(docker run --rm --pull never --network none --user 0 --entrypoint ffprobe \
        --volume "$1:/smoke-data:ro" "$DOCKET_IMAGE" -v error -show_entries stream=codec_type \
        -of csv=p=0 /smoke-data/export/1.mp4)
    printf '%s\n' "$tracks" | grep -qx video
    printf '%s\n' "$tracks" | grep -qx audio
}
assert_tracks "$DOCKET_DATA_DIR"
application=$(./scripts/compose.sh ps -q app)
docker exec "$application" /bin/sh -ec 'exec 7<> /app/data/.docket-write.lock; ! flock -n 7'
started_at=$(docker inspect -f '{{.State.StartedAt}}' "$application")
mkdir "$smoke_dir/no-space-bin"
cat > "$smoke_dir/no-space-bin/df" <<'SH'
#!/bin/sh
printf 'Avail\n0\n'
SH
chmod +x "$smoke_dir/no-space-bin/df"
if PATH="$smoke_dir/no-space-bin:$PATH" ./scripts/backup.sh "$smoke_dir/no-space.tar" > "$smoke_dir/no-space.log" 2>&1; then
    echo '备份空间不足时应退出。' >&2
    exit 1
fi
if ! grep -q '备份位置剩余空间不足' "$smoke_dir/no-space.log"; then
    cat "$smoke_dir/no-space.log" >&2
    exit 1
fi
test ! -e "$smoke_dir/no-space.tar"
test "$(docker inspect -f '{{.State.StartedAt}}' "$application")" = "$started_at"

mkdir "$smoke_dir/config-path-is-directory"
if DOCKET_CONFIG_FILE="$smoke_dir/config-path-is-directory" \
    ./scripts/backup.sh "$smoke_dir/invalid-config.tar" > "$smoke_dir/invalid-config.log" 2>&1; then
    echo '配置路径指向目录时应拒绝备份。' >&2
    exit 1
fi
grep -q '请检查配置文件路径' "$smoke_dir/invalid-config.log"
test ! -e "$smoke_dir/invalid-config.tar"
test "$(docker inspect -f '{{.State.StartedAt}}' "$application")" = "$started_at"
echo '错误配置路径在停止应用前被拒绝。'

sed 's/username: "admin"/username: "另一份配置"/' "$DOCKET_CONFIG_FILE" > "$smoke_dir/other-user.yaml"
grep -q 'username: "另一份配置"' "$smoke_dir/other-user.yaml"
assert_wrong_config_rejected() {
    if DOCKET_CONFIG_FILE="$smoke_dir/other-user.yaml" \
        ./scripts/backup.sh "$smoke_dir/other-user.tar" > "$smoke_dir/other-user.log" 2>&1; then
        echo '备份指向另一份配置时应拒绝。' >&2
        exit 1
    fi
    grep -q '备份配置与原应用不同' "$smoke_dir/other-user.log"
    test ! -e "$smoke_dir/other-user.tar"
}
assert_wrong_config_rejected
test "$(docker inspect -f '{{.State.StartedAt}}' "$application")" = "$started_at"
./scripts/compose.sh stop app
assert_wrong_config_rejected
test "$(docker inspect -f '{{.State.Running}}' "$application")" = false
(
    export COMPOSE_PROJECT_NAME="$COMPOSE_PROJECT_NAME-peer"
    assert_wrong_config_rejected
    ./scripts/backup.sh "$smoke_dir/upgrade-backup.tar"
    tar -xOf "$smoke_dir/upgrade-backup.tar" app/config.yaml | cmp - "$DOCKET_CONFIG_FILE"
)
test "$(docker inspect -f '{{.State.Running}}' "$application")" = false
./scripts/compose.sh start app
wait_app
COMPOSE_PROJECT_NAME="$COMPOSE_PROJECT_NAME-peer" DOCKET_CONFIG_FILE="$smoke_dir/other-user.yaml" \
    ./scripts/compose.sh create --no-build app
./scripts/backup.sh "$smoke_dir/stale-peer-backup.tar"
tar -xOf "$smoke_dir/stale-peer-backup.tar" app/config.yaml | cmp - "$DOCKET_CONFIG_FILE"
COMPOSE_PROJECT_NAME="$COMPOSE_PROJECT_NAME-peer" ./scripts/compose.sh rm -f app
wait_app
started_at=$(docker inspect -f '{{.State.StartedAt}}' "$application")

for variant in empty unrelated corrupt orphan-clip missing-startup-column invalid-export-row invalid-archived-timeline missing-modern-exports missing-legacy-exports legacy; do
    fixture="$smoke_dir/db-$variant"
    mkdir "$fixture"
    docker run --rm --pull never --network none --user 0 --entrypoint /bin/sh \
        --volume "$fixture:/fixture" --volume "$smoke_dir/stale-peer-backup.tar:/control.tar:ro" "$DOCKET_IMAGE" -ec '
        touch /fixture/app.db
        if [ "$1" = unrelated ]; then
            sqlite3 /fixture/app.db "CREATE TABLE unrelated (id INTEGER PRIMARY KEY);"
        elif [ "$1" = orphan-clip ] || [ "$1" = invalid-export-row ] || [ "$1" = invalid-archived-timeline ] || \
            [ "$1" = missing-modern-exports ] || [ "$1" = missing-legacy-exports ]; then
            tar -xOf /control.tar app/data/app.db > /fixture/app.db
            test "$(sqlite3 /fixture/app.db "SELECT count(*) FROM exports")" -gt 0
            case "$1" in
                orphan-clip) sqlite3 /fixture/app.db "UPDATE clips SET source_id=-1;" ;;
                invalid-export-row) sqlite3 /fixture/app.db "UPDATE exports SET created_at=NULL;" ;;
                invalid-archived-timeline)
                    sqlite3 /fixture/app.db "UPDATE projects SET archived=1; UPDATE clips SET in_frame=\"invalid\";" ;;
                missing-modern-exports) sqlite3 /fixture/app.db "DROP TABLE exports;" ;;
                missing-legacy-exports)
                    sqlite3 /fixture/app.db "DROP TABLE storage_transfer_jobs; DROP TABLE source_cleanup_jobs; DROP TABLE exports;" ;;
            esac
        elif [ "$1" = missing-startup-column ] || [ "$1" = legacy ] || [ "$1" = corrupt ]; then
            sqlite3 /fixture/app.db "
                CREATE TABLE projects(id INTEGER PRIMARY KEY,name TEXT NOT NULL);
                CREATE TABLE sources(id INTEGER PRIMARY KEY,project_id INTEGER NOT NULL,path TEXT NOT NULL,
                    proxy_path TEXT NOT NULL DEFAULT \"\",duration_sec REAL NOT NULL DEFAULT 0,status TEXT NOT NULL DEFAULT \"pending\");
                CREATE TABLE clips(id INTEGER PRIMARY KEY,project_id INTEGER NOT NULL,source_id INTEGER NOT NULL,
                    in_frame INTEGER NOT NULL,out_frame INTEGER NOT NULL,sort_order INTEGER NOT NULL);
                INSERT INTO projects VALUES(1,CAST(1 AS TEXT));"
            if [ "$1" = missing-startup-column ]; then
                sqlite3 /fixture/app.db "
                    CREATE TABLE exports(id INTEGER PRIMARY KEY,project_id INTEGER,file TEXT,params TEXT,created_at TEXT,status TEXT);
                    CREATE TABLE storage_transfer_jobs(id TEXT PRIMARY KEY,payload TEXT NOT NULL);"
            fi
        fi
        if [ "$1" = corrupt ]; then
            page_size=$(sqlite3 /fixture/app.db "PRAGMA page_size")
            root_page=$(sqlite3 /fixture/app.db "SELECT max(rootpage) FROM sqlite_schema")
            printf "\000" | dd of=/fixture/app.db bs=1 seek="$(((root_page - 1) * page_size))" conv=notrunc status=none
        fi
        chown -R app:app /fixture
    ' smoke "$variant"
    case "$variant" in
        empty|unrelated|corrupt) ;;
        *)
            DOCKET_DATA_DIR="$fixture" ./scripts/backup.sh "$fixture-backup.tar" > "$fixture-backup.log" 2>&1
            ./scripts/restore.sh "$fixture-backup.tar" "$fixture-restored" > "$fixture-restore.log" 2>&1
            warning='项目数据库检查警告'
            if [ "$variant" = legacy ]; then
                if grep -q "$warning" "$fixture-backup.log" "$fixture-restore.log"; then
                    echo '可迁移的旧数据库不应出现校验警告。' >&2
                    exit 1
                fi
            else
                if [ "$variant" = orphan-clip ]; then
                    warning='时间线片段缺少所属项目的素材'
                fi
                grep -q "$warning" "$fixture-backup.log"
                grep -q "$warning" "$fixture-restore.log"
            fi
            docker run --rm --pull never --network none --user 0 --entrypoint /bin/sh \
                --volume "$fixture:/before:ro" --volume "$fixture-restored/data:/after:ro" "$DOCKET_IMAGE" -ec '
                before=$(sha256sum < /before/app.db)
                after=$(sha256sum < /after/app.db)
                test "$before" = "$after"
            '
            continue
            ;;
    esac
    if DOCKET_DATA_DIR="$fixture" ./scripts/backup.sh "$fixture-backup.tar" > "$fixture-backup.log" 2>&1; then
        echo '无效数据库不应生成备份。' >&2
        exit 1
    fi
    grep -q '项目数据库校验失败' "$fixture-backup.log"
    test ! -e "$fixture-backup.tar"
    docker run --rm --pull never --network none --user 0 --entrypoint /bin/sh \
        --volume "$fixture:/fixture:ro" --volume "$DOCKET_CONFIG_FILE:/fixture-config.yaml:ro" "$DOCKET_IMAGE" -ec '
        mkdir -p /tmp/sample/app/data
        cp /fixture-config.yaml /tmp/sample/app/config.yaml
        cp /fixture/app.db /tmp/sample/app/data/app.db
        tar -cf - -C /tmp/sample app/config.yaml app/data
    ' > "$fixture-restore.tar"
    if ./scripts/restore.sh "$fixture-restore.tar" "$fixture-restored" > "$fixture-restore.log" 2>&1; then
        echo '无效数据库不应还原成新安装。' >&2
        exit 1
    fi
    grep -q '项目数据库校验失败' "$fixture-restore.log"
    test ! -e "$fixture-restored"
done
echo '备份和恢复均拒绝损坏数据库，保留可迁移旧库，并对孤立片段等项目数据问题显示警告。'

if COMPOSE_PROJECT_NAME="$COMPOSE_PROJECT_NAME-peer" \
    ./scripts/backup.sh "$smoke_dir/other-project.tar" > "$smoke_dir/other-project.log" 2>&1; then
    echo '同一数据目录正被另一 Compose 项目写入时应拒绝备份。' >&2
    exit 1
fi
grep -q '另一个应用正在使用这个数据目录' "$smoke_dir/other-project.log"
test ! -e "$smoke_dir/other-project.tar"
test "$(docker inspect -f '{{.State.StartedAt}}' "$application")" = "$started_at"
echo '同一数据目录被另一 Compose 项目使用时拒绝备份。'

docker run --rm --pull never --network none --user 0 --entrypoint /bin/sh \
    --volume "$DOCKET_DATA_DIR:/smoke-data" "$DOCKET_IMAGE" -ec 'ln -s app.db /smoke-data/rc1-fixture-link'
if ./scripts/backup.sh "$smoke_dir/rejected.tar" > "$smoke_dir/rejected-backup.log" 2>&1; then
    echo '含符号链接的数据目录应拒绝备份。' >&2
    exit 1
fi
grep -q '无法生成可恢复的备份' "$smoke_dir/rejected-backup.log"
test ! -e "$smoke_dir/rejected.tar"
wait_app
docker run --rm --pull never --network none --user 0 --entrypoint /bin/sh \
    --volume "$DOCKET_DATA_DIR:/smoke-data" "$DOCKET_IMAGE" -ec 'rm /smoke-data/rc1-fixture-link'
# Simulate older and current stopped-task copies before taking the real archive.
docker run --rm --pull never --network none --user 0 --entrypoint /bin/sh \
    --volume "$DOCKET_DATA_DIR:/smoke-data" "$DOCKET_IMAGE" -ec '
        cd /smoke-data
        mkdir -m 700 .import-910001 .import-910002
        printf "verified snapshot\n" > .import-910001/source-1.mp4
        printf "unverified old snapshot\n" > .import-910002/source-1.mp4
        digest=$(sha256sum .import-910001/source-1.mp4 | cut -d " " -f1)
        printf "{\"kind\":\"import\",\"folder\":\".import-910001\",\"copies\":{\"source-1.mp4\":\"%s\"}}\n" "$digest" > .import-910001/.source-snapshots.json
        chown -R 1000:1000 .import-910001 .import-910002
        touch -d "2 days ago" .import-910001 .import-910002
    '
backup_with_overlap_check() (
    gate="$smoke_dir/backup-gate"
    mkdir -p "$gate/second-install"
    tar -xzf "$bundle" -C "$gate/second-install"
    ln -s "$DOCKET_DATA_DIR" "$gate/shared data"
    printf "DOCKET_DATA_DIR='%s'\n" "$gate/shared data" > "$gate/second-install/docket-cut/.env"
    export RC1_BACKUP_GATE="$gate" RC1_REAL_DOCKER="$(command -v docker)" RC1_BACKUP_APP="$application"
    cp "$DOCKET_CONFIG_FILE" "$gate/original-config.yaml"
    sed 's/^  username: .*/  username: "rc1-backup-config-edit"/' "$DOCKET_CONFIG_FILE" > "$gate/edited-config.yaml"
    cat > "$gate/docker" <<'SH'
#!/bin/sh
for arg do
    case "$arg" in
        *'tar --xattrs'*'-cf -'*)
            touch "$RC1_BACKUP_GATE/paused"
            while [ ! -f "$RC1_BACKUP_GATE/resume" ]; do sleep 0.1; done
            if [ -f "$RC1_BACKUP_GATE/edited-config.yaml" ]; then
                cat "$RC1_BACKUP_GATE/edited-config.yaml" > "$DOCKET_CONFIG_FILE"
            fi
            break
            ;;
    esac
done
case "$*" in
    "start ${RC1_BACKUP_APP:-}"|*' start app')
        printf '%s\n' "$$" > "$RC1_BACKUP_GATE/restart-pid"
        touch "$RC1_BACKUP_GATE/restarting"
        while [ ! -f "$RC1_BACKUP_GATE/resume-start" ]; do sleep 0.1; done
        ;;
esac
exec "$RC1_REAL_DOCKER" "$@"
SH
    chmod +x "$gate/docker"
    PATH="$gate:$PATH" ./scripts/backup.sh "$smoke_dir/backup-smoke.tar" > "$gate/first.log" 2>&1 &
    first=$!
    trap 'touch "$gate/resume" "$gate/resume-start"; wait "$first" || true; cat "$gate/original-config.yaml" > "$DOCKET_CONFIG_FILE"' 0
    wait_for_gate() {
        for count in $(seq 1 300); do
            [ ! -f "$gate/$1" ] || return 0
            sleep 0.1
        done
        printf '未到达备份检查点 %s。\n' "$1" >&2
        cat "$gate/first.log" >&2
        return 1
    }
    assert_competing_backup_rejected() (
        test "$(docker inspect -f '{{.State.Running}}' "$application")" = false
        cd "$gate/second-install/docket-cut"
        unset DOCKET_DATA_DIR
        if ./scripts/backup.sh "$smoke_dir/overlapping.tar" > "$gate/second.log" 2>&1; then
            echo '同一个数据目录的第一份备份未完成时应拒绝第二份。' >&2
            exit 1
        fi
        grep -q '已有备份正在进行' "$gate/second.log"
        test ! -e "$smoke_dir/overlapping.tar"
        test "$(docker inspect -f '{{.State.Running}}' "$application")" = false
    )
    wait_for_gate paused
    assert_competing_backup_rejected
    touch "$gate/resume"
    wait_for_gate restarting
    test -f "$smoke_dir/backup-smoke.tar"
    cmp "$DOCKET_CONFIG_FILE" "$gate/edited-config.yaml"
    tar -xOf "$smoke_dir/backup-smoke.tar" app/config.yaml | cmp - "$gate/original-config.yaml"
    cat "$gate/original-config.yaml" > "$DOCKET_CONFIG_FILE"
    assert_competing_backup_rejected
    if grep -q '备份已保存' "$gate/first.log"; then
        echo '应用还没恢复时不能报告备份已保存。' >&2
        exit 1
    fi
    kill -HUP "$first" "$(cat "$gate/restart-pid")"
    touch "$gate/resume-start"
    wait "$first"
    trap - 0
    cat "$gate/first.log"
    echo '并行备份被拒绝，归档保留原应用配置，终端断开后原应用仍能恢复。'
)
backup_with_overlap_check
wait_app

backup_with_lost_lock_check() (
    first_gate="$smoke_dir/backup-lost-lock"
    second_gate="$smoke_dir/backup-takeover"
    mkdir "$first_gate" "$second_gate"
    export RC1_REAL_DOCKER="$(command -v docker)"
    first=
    second=
    trap 'touch "$first_gate/resume" "$second_gate/resume"; wait || true' 0
    await_archive() {
        for count in $(seq 1 300); do
            [ ! -f "$1/paused" ] || return 0
            sleep 0.1
        done
        cat "$1/log" >&2
        return 1
    }
    PATH="$smoke_dir/backup-gate:$PATH" RC1_BACKUP_GATE="$first_gate" \
        ./scripts/backup.sh "$smoke_dir/lost-first.tar" > "$first_gate/log" 2>&1 &
    first=$!
    await_archive "$first_gate"
    holder=$(docker ps -q --filter "label=com.docker.compose.project=$COMPOSE_PROJECT_NAME" \
        --filter label=com.docker.compose.oneoff=True)
    test -n "$holder"
    docker kill "$holder" >/dev/null
    PATH="$smoke_dir/backup-gate:$PATH" RC1_BACKUP_GATE="$second_gate" \
        ./scripts/backup.sh "$smoke_dir/lost-second.tar" > "$second_gate/log" 2>&1 &
    second=$!
    await_archive "$second_gate"
    touch "$first_gate/resume"
    if wait "$first"; then
        echo '已经失去数据目录锁的备份不能成功。' >&2
        exit 1
    fi
    grep -q '应用需要手动恢复' "$first_gate/log"
    test ! -e "$smoke_dir/lost-first.tar"
    test "$(docker inspect -f '{{.State.Running}}' "$application")" = false
    touch "$second_gate/resume"
    wait "$second"
    test -f "$smoke_dir/lost-second.tar"
    test "$(docker inspect -f '{{.State.Running}}' "$application")" = false
    trap - 0
    ./scripts/compose.sh start app
    echo '原备份失锁后不再重启应用，接手的备份在停写状态下完成。'
)
backup_with_lost_lock_check
wait_app
test "$(od -An -tx1 -N2 "$smoke_dir/backup-smoke.tar" | tr -d ' \n')" != 1f8b
./scripts/restore.sh "$smoke_dir/backup-smoke.tar" "$smoke_dir/restored"
./scripts/compose.sh stop app
export DOCKET_CONFIG_FILE="$smoke_dir/restored/config.yaml"
export DOCKET_DATA_DIR="$smoke_dir/restored/data"
./scripts/compose.sh up -d --no-build
wait_app
docker run --rm --pull never --network none --user 0 --entrypoint /bin/sh \
    --volume "$DOCKET_DATA_DIR:/smoke-data:ro" "$DOCKET_IMAGE" -ec '
        test ! -e /smoke-data/.import-910001
        grep -qx "unverified old snapshot" /smoke-data/.import-910002/source-1.mp4
    '
echo '备份恢复后回收了可核对的暂存副本，并保留缺少归属凭据的旧文件。'
curl -fsS -c "$smoke_dir/session" -H 'Content-Type: application/json' \
    -d "{\"username\":\"admin\",\"password\":\"$fixture_password\"}" "$base/api/login" >/dev/null
curl -fsS -b "$smoke_dir/session" "$base/api/projects" | grep -q 'RC1 安装试剪'
assert_tracks "$DOCKET_DATA_DIR"
curl -fsS -b "$smoke_dir/session" "$base/files/export/1.mp4" -o "$smoke_dir/restored-export.mp4"
restored_tracks=$(ffprobe -v error -show_entries stream=codec_type -of csv=p=0 "$smoke_dir/restored-export.mp4")
printf '%s\n' "$restored_tracks" | grep -qx video
printf '%s\n' "$restored_tracks" | grep -qx audio
echo '成片与恢复后的文件均确认包含视频和音频，项目和登录配置已恢复。'

docker run --rm --pull never --network none --user 0 --entrypoint /bin/sh \
    --volume "$DOCKET_DATA_DIR:/smoke-data" "$DOCKET_IMAGE" -ec '
        chown 1001:1000 /smoke-data/export
        chmod 0775 /smoke-data/export
        test "$(stat -c "%u:%g %a" /smoke-data/export)" = "1001:1000 775"
        printf "成片删除测试使用的文件系统为 %s。\n" "$(stat -f -c %T /smoke-data/export)"
    '
curl -fsS -b "$smoke_dir/session" -H 'Range: bytes=0-31' "$base/files/export/1.mp4" -o /dev/null
curl -fsS -b "$smoke_dir/session" -X DELETE -H 'Content-Type: application/json' \
    -d '{"confirm":true,"file":"/files/export/1.mp4"}' "$base/api/exports/1" -o "$smoke_dir/deleted-export.json"
node -e '
    const assert = require("node:assert/strict");
    const { results } = require(process.argv[1]);
    assert.equal(results[0].outcome, "deleted", JSON.stringify(results));
' "$smoke_dir/deleted-export.json"
docker run --rm --pull never --network none --user 0 --entrypoint /bin/sh \
    --volume "$DOCKET_DATA_DIR:/smoke-data:ro" "$DOCKET_IMAGE" -ec 'test ! -e /smoke-data/export/1.mp4'
echo '另一账号拥有的同组可写 0775 目录通过成片播放和确认删除。'

# A short-lived Running status is not a successful restart after backup.
cp "$DOCKET_CONFIG_FILE" "$smoke_dir/restart-good.yaml"
sed 's/addr: ":8080"/addr: "192.0.2.123:8080"/' "$smoke_dir/restart-good.yaml" > "$smoke_dir/restart-unavailable.yaml"
grep -q '192.0.2.123:8080' "$smoke_dir/restart-unavailable.yaml"
cat "$smoke_dir/restart-unavailable.yaml" > "$DOCKET_CONFIG_FILE"
if ./scripts/backup.sh "$smoke_dir/restart-failed.tar" > "$smoke_dir/restart-failed.log" 2>&1; then
    echo '应用无法重新启动时不能报告备份成功。' >&2
    exit 1
fi
grep -q '应用需要手动恢复' "$smoke_dir/restart-failed.log"
grep -q '备份文件已保留' "$smoke_dir/restart-failed.log"
./scripts/restore.sh "$smoke_dir/restart-failed.tar" "$smoke_dir/restart-failed-restored"
docker run --rm --pull never --network none --user 0 --entrypoint /bin/sh \
    --volume "$smoke_dir/restart-failed-restored/data:/smoke-data" "$DOCKET_IMAGE" -ec '
        test "$(sqlite3 -readonly /smoke-data/app.db "PRAGMA integrity_check;")" = ok
    '
cat "$smoke_dir/restart-good.yaml" > "$DOCKET_CONFIG_FILE"
./scripts/compose.sh start app
wait_app
echo '备份识别启动失败，保留可恢复归档且给出手工恢复提示。'

sed 's/addr: ":8080"/addr: "127.0.0.1:18086"/' "$smoke_dir/restart-good.yaml" > "$smoke_dir/custom-listener.yaml"
grep -q '127.0.0.1:18086' "$smoke_dir/custom-listener.yaml"
cat "$smoke_dir/custom-listener.yaml" > "$DOCKET_CONFIG_FILE"
./scripts/compose.sh restart app
application=$(./scripts/compose.sh ps -q app)
for count in $(seq 1 40); do
    health=$(docker inspect -f '{{.State.Health.Status}}' "$application")
    [ "$health" != healthy ] || break
    sleep 1
done
test "$health" = healthy
./scripts/backup.sh "$smoke_dir/custom-listener.tar" > "$smoke_dir/custom-listener.log" 2>&1
grep -qx '备份已保存。' "$smoke_dir/custom-listener.log"
test -s "$smoke_dir/custom-listener.tar"
test "$(docker inspect -f '{{.State.Status}} {{.State.Health.Status}}' "$application")" = 'running healthy'
echo '应用使用自定义监听地址时，备份也能等到同一容器恢复健康。'
