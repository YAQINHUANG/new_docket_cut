#!/bin/sh
set -eu

db=$1
test -f "$db" && test -s "$db"

# Check the core tables and columns shared by the previous release and RC1.
# A valid, newly initialized project database may have zero projects.
result=$(sqlite3 -batch -bail -readonly -init /dev/null "$db" <<'SQL'
    PRAGMA integrity_check;
    SELECT count(*) FROM sqlite_schema
        WHERE type = 'table' AND name IN ('projects', 'sources', 'clips', 'exports');
    SELECT id,name FROM projects LIMIT 0;
    SELECT id,project_id,path,proxy_path,status FROM sources LIMIT 0;
    SELECT id,project_id,source_id,in_frame,out_frame FROM clips LIMIT 0;
    SELECT id,project_id,file,status FROM exports LIMIT 0;
SQL
)
test "$result" = "$(printf 'ok\n4')"
