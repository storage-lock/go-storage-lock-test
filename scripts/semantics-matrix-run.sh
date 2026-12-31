#!/usr/bin/env bash
# 逐后端跑完整锁语义套件（7 套件：Semantics / ReadWriteLock / FairQueue / FairLock /
# Ownership / Lifecycle / AtomicBatch），记录每个后端的 PASS 子测试数与耗时，
# 并在结尾给出 NEW_BACKENDS_PASS>=N 的汇总行（供 CI / goal validate 用 grep 判定）。
#
# 用法：
#   scripts/semantics-matrix-run.sh                # 默认：本地 7 + mariadb + cassandra + mongodb
#   scripts/semantics-matrix-run.sh mariadb cassandra mongodb
#   scripts/semantics-matrix-run.sh --all           # 默认列表之外再加 redis/etcd/mysql/... 全部可起的
#   scripts/semantics-matrix-run.sh --list          # 只列后端与所需环境变量
#
# 环境变量：每个后端用自己的 *_DSN / *_URI（见 --list 输出），脚本只在设置了对应变量时
# 才跑该后端；服务没起、变量没设的后端会被跳过并打印原因（不静默、不灰掉）。
#
# 输出：
#   BACKEND <名字> STATUS=ok|fail|empty PASS=<n> SKIP=<n> TIME=<秒> LOG=<路径>
#       PASS/SKIP 计数口径与 docs/ops/SEMANTICS_MATRIX.md 相同：后端父行 + 各子测试，
#       所以 35 PASS + 2 SKIP 表示 34 个用例通过、2 个 MultiLock 用例按能力位跳过。
#   NEW_BACKENDS_PASS>=<n>            # 新增（此前未验证过）后端里全 PASS 的个数
#   NEW_BACKENDS_PASS>=3             # 达标行（校验命令 grep 这一行）
#
# 日志目录默认 /tmp/storage-lock-semantics/<时间戳>/，可用 OUT_DIR 覆盖。
set -uo pipefail

export PATH="$HOME/.local/bin:${PATH}"
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# 脚本放在 go-storage-lock-test/scripts/ 下（随仓库版本化）。如果上一级就是测试仓本身
# （存在 backends/ 与 go.mod），直接用它；否则（例如被 worktree 根目录的转发脚本调用时
# 通过软链/复制放在别处）退回按工作区根布局推导。
if [ -d "$SCRIPT_DIR/../backends" ] && [ -f "$SCRIPT_DIR/../go.mod" ]; then
  TEST_REPO="$(cd "$SCRIPT_DIR/.." && pwd)"
  REPO_ROOT="$(cd "$TEST_REPO/.." && pwd)"
else
  REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
  TEST_REPO="$REPO_ROOT/go-storage-lock-test"
fi
GOWORK_FILE="$REPO_ROOT/go.work"
BACKENDS_DIR="$TEST_REPO/backends"

# 后端清单：名字 → build tag（空表示无 tag，始终编译）+ 必需环境变量（逗号分隔，全空则可直接跑）
declare -A TAG ENVV NEW
TAG[memory]=""
TAG[filesystem]=""
TAG[sqlite3]=""
TAG[leveldb]=""
TAG[kv]=""
TAG[http]=""
TAG[rocksdb]="storage_lock_rocksdb"
TAG[mariadb]="storage_lock_mariadb";     ENVV[mariadb]="STORAGE_LOCK_MARIADB_DSN"
TAG[cassandra]="storage_lock_cassandra"; ENVV[cassandra]="STORAGE_LOCK_CASSANDRA_HOSTS"
TAG[mongodb]="storage_lock_mongodb";     ENVV[mongodb]="STORAGE_LOCK_MONGO_URI"
TAG[redis]="storage_lock_redis";         ENVV[redis]="STORAGE_LOCK_REDIS_URI"
TAG[etcd]="storage_lock_etcd";           ENVV[etcd]="STORAGE_LOCK_ETCD_ENDPOINTS"
TAG[mysql]="storage_lock_mysql";         ENVV[mysql]="STORAGE_LOCK_MYSQL_DSN"
TAG[postgresql]="storage_lock_postgresql"; ENVV[postgresql]="STORAGE_LOCK_POSTGRESQL_DSN"
TAG[zookeeper]="storage_lock_zookeeper"; ENVV[zookeeper]="STORAGE_LOCK_ZOOKEEPER_HOSTS"
TAG[memcache]="storage_lock_memcache";   ENVV[memcache]="STORAGE_LOCK_MEMCACHE_SERVERS"
TAG[ledisdb]="storage_lock_ledisdb";     ENVV[ledisdb]="STORAGE_LOCK_LEDISDB_URI"
TAG[tidb]="storage_lock_tidb";           ENVV[tidb]="STORAGE_LOCK_TIDB_DSN"
TAG[firebird]="storage_lock_firebird";   ENVV[firebird]="STORAGE_LOCK_FIREBIRD_DSN"
TAG[dynamodb]="storage_lock_dynamodb";   ENVV[dynamodb]="STORAGE_LOCK_DYNAMODB_ENDPOINT"
TAG[s3]="storage_lock_s3";               ENVV[s3]="STORAGE_LOCK_S3_ENDPOINT"

# 默认列表：本地 7 个 + 本迭代新验证的 3 个真实服务后端（mariadb / cassandra / mongodb）
DEFAULT_BACKENDS=(memory filesystem sqlite3 leveldb kv http rocksdb mariadb cassandra mongodb)
# 只有这些算「本迭代新验证」的后端，参与 NEW_BACKENDS_PASS 计数
NEW[mariadb]=1
NEW[cassandra]=1
NEW[mongodb]=1
NEW[redis]=1
NEW[etcd]=1
NEW[mysql]=1
NEW[postgresql]=1
NEW[zookeeper]=1
NEW[memcache]=1
NEW[ledisdb]=1
NEW[tidb]=1
NEW[firebird]=1
NEW[dynamodb]=1

usage() { sed -n '2,30p' "${BASH_SOURCE[0]}" | sed 's/^# /  /;s/^#//'; }

list_backends() {
  echo "后端清单（名字 — build tag — 必需环境变量）："
  for name in "${DEFAULT_BACKENDS[@]}"; do
    printf '  %-10s  tag=%-26s env=%s\n' "$name" "${TAG[$name]:-<无>}" "${ENVV[$name]:-<无>}"
  done
}
show_env_hints() {
  cat <<'EOF'
默认清单里真实服务后端的连接方式（按本机 docker 端口；用你自己的实例时覆盖这些变量）：
  STORAGE_LOCK_MARIADB_DSN     root:<密码>@tcp(127.0.0.1:13310)/storage_lock_test?parseTime=true
  STORAGE_LOCK_CASSANDRA_HOSTS 127.0.0.1:9042        （可选 STORAGE_LOCK_CASSANDRA_KEYSPACE）
  STORAGE_LOCK_MONGO_URI       mongodb://127.0.0.1:37017
变量未设置的对应后端会被跳过（不跑、不静默），在结尾汇总里单列。
EOF
}

ARGS=()
ADD_ALL=0
for a in "$@"; do
  case "$a" in
    -h|--help) usage; show_env_hints; exit 0 ;;
    --list) list_backends; show_env_hints; exit 0 ;;
    --all) ADD_ALL=1 ;;
    *) ARGS+=("$a") ;;
  esac
done
if [ "$ADD_ALL" = "1" ]; then
  for name in redis etcd mysql postgresql zookeeper memcache ledisdb tidb firebird dynamodb s3; do
    ARGS+=("$name")
  done
fi
[ "${#ARGS[@]}" -eq 0 ] && ARGS=("${DEFAULT_BACKENDS[@]}")

STAMP="$(date +%Y%m%d-%H%M%S)"
OUT="${OUT_DIR:-/tmp/storage-lock-semantics/$STAMP}"
mkdir -p "$OUT"
SUMMARY="$OUT/summary.txt"

total=0; ok_count=0; fail_count=0; empty_count=0; skip_env=0; new_pass=0
FAILED=(); EMPTY=(); SKIPPED_ENV=(); NEW_OK=()

run_one() {
  local name="$1"
  local tag="${TAG[$name]-__unknown__}"
  if [ "$tag" = "__unknown__" ]; then
    echo "BACKEND $name STATUS=unknown （脚本里没有这个名字，加进 TAG/ENVV 表）"
    return
  fi
  local need="${ENVV[$name]-}"
  if [ -n "$need" ]; then
    local missing=""
    for v in $need; do [ -z "${!v:-}" ] && missing="$missing $v"; done
    # cassandra 的 keyspace 有默认值，不算必需
    if [ -n "$missing" ]; then
      echo "BACKEND $name STATUS=skip-env 缺少环境变量:$missing"
      SKIPPED_ENV+=("$name")
      skip_env=$((skip_env + 1))
      return
    fi
  fi

  local log="$OUT/$name.log"
  local tags_opt=()
  [ -n "$tag" ] && tags_opt=(-tags "$tag")
  local start end
  start=$(date +%s)
  (
    cd "$BACKENDS_DIR" || exit 1
    GOWORK="$GOWORK_FILE" go test "${tags_opt[@]}" -count=1 -timeout 40m \
      -run "TestRegisteredBackends/$name" -v . >"$log" 2>&1
  )
  local rc=$?
  end=$(date +%s)

  local pass skip fail
  # 计数口径与 docs/ops/SEMANTICS_MATRIX.md 一致：`--- PASS: TestRegisteredBackends/<名字>`（后端父行）
  # 加上它的子测试 `.../<名字>/<用例>`。因此 35 PASS 意味着 34 个用例 + 1 个后端父行。
  pass=$(grep -cE -- "--- PASS: TestRegisteredBackends/$name( |/)" "$log" 2>/dev/null || true)
  skip=$(grep -cE -- "--- SKIP: TestRegisteredBackends/$name( |/)" "$log" 2>/dev/null || true)
  fail=$(grep -cE -- "--- FAIL: TestRegisteredBackends/$name( |/)" "$log" 2>/dev/null || true)
  pass=${pass:-0}; skip=${skip:-0}; fail=${fail:-0}
  local secs=$((end - start))

  local line
  if [ "$rc" -ne 0 ] || [ "$fail" -ne 0 ]; then
    line="BACKEND $name STATUS=fail PASS=$pass SKIP=$skip TIME=$secs LOG=$log"
    FAILED+=("$name")
    fail_count=$((fail_count + 1))
  elif [ "$pass" -eq 0 ]; then
    line="BACKEND $name STATUS=empty PASS=0 SKIP=$skip TIME=$secs LOG=$log （没有跑到任何子测试，视为未验证；先看日志末行是 no tests to run 还是服务不可用）"
    EMPTY+=("$name")
    empty_count=$((empty_count + 1))
  else
    line="BACKEND $name STATUS=ok PASS=$pass SKIP=$skip TIME=$secs LOG=$log"
    ok_count=$((ok_count + 1))
    if [ "${NEW[$name]-}" = "1" ]; then
      NEW_OK+=("$name")
      new_pass=$((new_pass + 1))
    fi
  fi
  echo "$line"
  echo "$line" >>"$SUMMARY"
  total=$((total + 1))
}

echo "== 语义矩阵逐后端运行（$OUT）=="
echo "== 语义矩阵逐后端运行（$OUT）==" >>"$SUMMARY"
for name in "${ARGS[@]}"; do
  run_one "$name"
done

{
  echo
  echo "== 汇总 =="
  echo "参与后端：$total；PASS $ok_count；FAIL $fail_count；空跑 $empty_count；缺环境变量跳过 $skip_env"
  [ "${#FAILED[@]}" -gt 0 ] && echo "失败：${FAILED[*]}"
  [ "${#EMPTY[@]}" -gt 0 ] && echo "空跑：${EMPTY[*]}"
  [ "${#SKIPPED_ENV[@]}" -gt 0 ] && echo "缺环境变量跳过：${SKIPPED_ENV[*]}"
  echo "NEW_BACKENDS_PASS>=${new_pass}   （本迭代新验证且全 PASS 的后端：${NEW_OK[*]:-无}）"
  if [ "$new_pass" -ge 3 ]; then
    echo "NEW_BACKENDS_PASS>=3 ✓"
  else
    echo "NEW_BACKENDS_PASS=${new_pass} 未达标（要求 >=3，见上面的失败/跳过原因）"
  fi
} | tee -a "$SUMMARY"

[ "$fail_count" -eq 0 ] && [ "$new_pass" -ge 3 ]
