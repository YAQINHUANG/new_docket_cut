#!/bin/sh
set -eu

if [ "$#" -ne 2 ] || ! printf '%s\n' "$1" | grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$'; then
    echo '用法：./scripts/package-release.sh v1.0.0-rc1 输出文件.tar.gz' >&2
    exit 1
fi
version=$1
destination=$(cd "$(dirname "$2")" && pwd)/$(basename "$2")
cd "$(dirname "$0")/.."
stage=$(mktemp -d)
trap 'rm -rf -- "$stage"' EXIT
mkdir -p "$stage/docket-cut/scripts"
sed "s/v1\.0\.0-rc1/$version/g" docker-compose.yml > "$stage/docket-cut/docker-compose.yml"
sed "s/v1\.0\.0-rc1/$version/g" docs/install/README.md > "$stage/docket-cut/README.md"
sed 's@"\./media"@"/app/media"@' config.example.yaml > "$stage/docket-cut/config.example.yaml"
cp docker-compose.qsv.yml "$stage/docket-cut/"
cp scripts/compose.sh scripts/backup.sh scripts/restore.sh "$stage/docket-cut/scripts/"
tar -czf "$destination" -C "$stage" docket-cut
