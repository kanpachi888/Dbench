#!/usr/bin/env bash
# Starts exactly one disposable DB. No host data mounts or fixed host ports.
set -euo pipefail
cd "$(dirname "$0")/.."
db=${1:-}
pass="Db1$(openssl rand -hex 12)"
case "$db" in
  pg)
    image=postgres:17-alpine
    port=5432
    args=(-e POSTGRES_PASSWORD="$pass" -e POSTGRES_DB=dbench)
    ;;
  mysql)
    image=mysql:8.4
    port=3306
    args=(-e MYSQL_DATABASE=dbench -e MYSQL_USER=dbench -e MYSQL_PASSWORD="$pass" -e MYSQL_RANDOM_ROOT_PASSWORD=yes)
    ;;
  mssql)
    if [[ ${ACCEPT_EULA:-} != Y ]]; then
      echo 'Set ACCEPT_EULA=Y only if you accept the Microsoft SQL Server license.' >&2
      exit 1
    fi
    image=mcr.microsoft.com/mssql/server:2022-latest
    port=1433
    args=(--platform linux/amd64 --memory=2g -e ACCEPT_EULA=Y -e MSSQL_PID=Developer -e MSSQL_SA_PASSWORD="$pass")
    ;;
  oracle)
    image=gvenzl/oracle-free:23-slim
    port=1521
    args=(--memory=2g -e ORACLE_PASSWORD="$pass" -e APP_USER=dbench -e APP_USER_PASSWORD="$pass")
    ;;
  *) echo 'usage: scripts/integration.sh pg|mysql|mssql|oracle' >&2; exit 1 ;;
esac

go build -o bin/dbench ./cmd/dbench
id=$(docker run --rm -d -p "127.0.0.1::$port" "${args[@]}" "$image")
trap 'docker stop -t 5 "$id" >/dev/null 2>&1 || true' EXIT
echo "Testing $db using temporary container ${id:0:12}"
addr=$(docker port "$id" "$port/tcp")
probe=examples/read.sql
export DBENCH_HOST=127.0.0.1 DBENCH_PORT="${addr##*:}" DBENCH_PASSWORD="$pass"
export DBENCH_USER=dbench DBENCH_DATABASE=dbench
case "$db" in
  pg) DBENCH_USER=postgres ;;
  mssql) DBENCH_USER=sa; DBENCH_DATABASE=master ;;
  oracle) DBENCH_DATABASE=FREEPDB1; probe=examples/oracle.sql ;;
esac
export DBENCH_TEST_DB="$db" DBENCH_TEST_CONTAINER="$id"
for i in {1..120}; do
  if bin/dbench run -db "$db" -host "$DBENCH_HOST" -port "$DBENCH_PORT" -user "$DBENCH_USER" \
    -database "$DBENCH_DATABASE" -script "$probe" -n 1 >/dev/null 2>&1; then
    go test -count=1 -timeout=5m -run '^TestLive$' -v ./cmd/dbench
    exit 0
  fi
  if [[ $(docker inspect --format '{{.State.Running}}' "$id" 2>/dev/null) != true ]]; then
    echo "$db stopped during startup" >&2
    exit 1
  fi
  sleep 1
done
echo "$db did not become ready" >&2
exit 1
