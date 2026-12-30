#!/usr/bin/env bash
# 跑全部存储后端的分布式锁语义测试。
#
# 本地后端（memory、filesystem、leveldb、kv、http、sqlite3）不需要任何服务，始终编译进来。
# 其余后端在 backends/ 模块里由各自的构建标签控制：只有显式 `-tags` 打开、
# 且环境变量指向的服务确实在监听时才会真正跑；否则套件把它 Skip 掉并打印原因。
#
# 用法：
#   docker compose -f docker/docker-compose.yml up -d
#   ./run-all.sh                                    # 本地 6 个后端
#   ./run-all.sh -tags storage_lock_redis           # 本地 + redis
#   ./run-all.sh -tags "storage_lock_redis storage_lock_etcd" -v
#
# 注意：根模块（本目录）与 backends/ 是两个独立模块，后者有 build tag。
# 只跑 `go test .` 会漏掉全部注册后端，所以这里两段都跑。
set -euo pipefail
cd "$(dirname "$0")"

export STORAGE_LOCK_REDIS_URI="${STORAGE_LOCK_REDIS_URI:-redis://localhost:16379}"
export STORAGE_LOCK_ETCD_ENDPOINTS="${STORAGE_LOCK_ETCD_ENDPOINTS:-localhost:2379}"
export STORAGE_LOCK_MYSQL_DSN="${STORAGE_LOCK_MYSQL_DSN:-root:rootpass@tcp(127.0.0.1:13307)/storage_lock_test?parseTime=true}"
export STORAGE_LOCK_POSTGRESQL_DSN="${STORAGE_LOCK_POSTGRESQL_DSN:-postgres://postgres:pgpass@127.0.0.1:15432/storage_lock_test?sslmode=disable}"
export STORAGE_LOCK_MONGO_URI="${STORAGE_LOCK_MONGO_URI:-mongodb://localhost:27017}"
export STORAGE_LOCK_S3_ENDPOINT="${STORAGE_LOCK_S3_ENDPOINT:-localhost:9000}"
export STORAGE_LOCK_S3_ACCESS_KEY="${STORAGE_LOCK_S3_ACCESS_KEY:-minioadmin}"
export STORAGE_LOCK_S3_SECRET_KEY="${STORAGE_LOCK_S3_SECRET_KEY:-minioadmin}"
export STORAGE_LOCK_ZOOKEEPER_HOSTS="${STORAGE_LOCK_ZOOKEEPER_HOSTS:-localhost:2181}"
export STORAGE_LOCK_MEMCACHE_SERVERS="${STORAGE_LOCK_MEMCACHE_SERVERS:-localhost:11212}"
export STORAGE_LOCK_LEDISDB_URI="${STORAGE_LOCK_LEDISDB_URI:-redis://localhost:16380}"

rc=0

echo "== 1/2 根模块：本地语义套件（memory/filesystem/sqlite3，7 个套件全跑）=="
go test -count=1 -timeout 90m ./... "$@" || rc=$?

echo
echo "== 2/2 backends 模块：注册后端语义套件 =="
( cd backends && GOWORK=off go test -count=1 -timeout 90m "$@" . ) || rc=$?

echo
echo "== 后端覆盖清单（49 个注册后端，逐个说明本次是否启用）=="
# 每个 backend 文件一是 build tag（无 tag 即始终编译），二是 RegisterBackend 的名字。
ENABLED_TAGS=""
for a in "$@"; do
  case "$a" in
    -tags=*) ENABLED_TAGS="$ENABLED_TAGS ${a#-tags=}" ;;
  esac
done
prev=""
for a in "$@"; do
  [ "$prev" = "-tags" ] && ENABLED_TAGS="$ENABLED_TAGS $a"
  prev="$a"
done

total=0
enabled=0
skipped=0
for f in backends/*.go; do
  # 一个文件可能注册多个后端（local.go 注册 6 个），要把所有 RegisterBackend 名字都取出来。
  names="$(grep -oE 'RegisterBackend\("[^"]+"' "$f" 2>/dev/null | sed -E 's/RegisterBackend\("//; s/"$//' || true)"
  [ -z "$names" ] && continue
  tag="$(sed -n '1,8p' "$f" | grep -oE '//go:build [A-Za-z0-9_]+' | awk '{print $2}' || true)"
  while IFS= read -r name; do
    [ -z "$name" ] && continue
    total=$((total + 1))
    if [ -z "$tag" ]; then
      echo "  [本地] $name"
      enabled=$((enabled + 1))
    elif echo " $ENABLED_TAGS " | grep -q " $tag "; then
      echo "  [启用] $name (-tags $tag)"
      enabled=$((enabled + 1))
    else
      echo "  [跳过] $name — 需要 -tags $tag（对应服务未在本轮启用）"
      skipped=$((skipped + 1))
    fi
  done <<< "$names"
done
echo "  ---- 合计 $total 个注册后端：启用 $enabled，跳过 $skipped ----"

exit "$rc"
