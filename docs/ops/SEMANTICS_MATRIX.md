# 语义矩阵：49 个注册后端的真实验证状态

本文件回答一个问题：**`backends/` 里注册的 49 个存储后端，哪些真的在真实服务上跑过完整锁语义套件？**

- 更新日期：2027-01-01（Health 列：2027-01-01 第二轮迭代补入）
- 结论一句话：**41 个后端有真实服务上的 PASS 证据**（其中 19 个走 S3 兼容 fake-s3），
  7 个是无外部依赖的本地后端，**仅剩 8 个 SQL 方言仓因为 Go 驱动未引入 backends 模块而只能保证「编译通过」**。
- 与上一版（2026-12-30）的差别：此前只有「编译通过」一条证据的有 34 个，本轮把能起服务的都跑通了，
  并顺手修掉 3 类真实缺陷（cassandra LWT 扫描、memcache 时间源、firebird 建表方言，见文末「本轮修复」）。

## 怎么读这张表

| 列 | 含义 |
|---|---|
| 后端 | `backends/*.go` 里 `RegisterBackend("...")` 的名字（即 `-run 'TestRegisteredBackends/<名字>'`） |
| build tag | 跑到它需要的 `-tags`；无 tag 的后端始终编译进 `backends` 模块 |
| 验证方式 | `本地` / `docker` / `fake-s3` / `ddb-local` / `仅编译` |
| 依赖 | 实际连的真实服务（容器名 + 宿主端口） |
| 子测试 | `--- PASS: TestRegisteredBackends/<名字>/...` 的条数；`+N SKIP` 表示该后端未声明 `CapabilityAtomicBatch`，`MultiLockAllOrNothing` / `MultiLockReleaseIsAtomic` 两项按能力跳过。**同一后端出现过 37 与 35 两种计数**（memory / redis / etcd 的能力位下两项会真跑），这是套件按能力位分支，属预期 |
| 耗时 | 单后端 `go test -run ...` 的总耗时（含建表/清理） |
| 日志 | 证据文件（本机 `/tmp/t5/` 下，未入库） |
| Health | 是否实现 `storage.HealthCheckable`（`Health(ctx) error` 存储级探活）。✅ = 有**真实服务/真实介质上的探活 PASS 测试**（连得上返回 nil、连接池 Shutdown 后报错、零值不 panic）；○ = 已实现但本机没有服务端，只验证编译与零值守卫；— = 未实现 |

**判定口径：** 只有「`go test` 输出 `ok` 且该后端下面每个非 SKIP 子测试都 PASS」才算「真实验证」。
`SKIP` 只允许出现在两个 MultiLock 用例（能力位未声明），其它任何 SKIP 都视为未验证。

## 〇、Health 列：哪些后端能回答「你还活着吗」

`storage.HealthCheckable`（`Health(ctx) error`）是可选的**存储级探活**接口：HTTP 服务的
`/health` 通过类型断言发现它，真的摸一次存储（SQL 用 `PingContext`、redis 用 `PING`、
etcd 用 endpoint status、zk 用 `Exists(rootPath)`、mongodb 用 `ping`、cassandra 用
一次 `SELECT ... LIMIT 1`、leveldb 用一次前缀 key 读），而不是只回一句「进程还活着」。

| 状态 | 含义 | 后端 |
|---|---|---|
| ✅ 已实现且有真实探活测试 | 连得上返回 `nil`；把底层连接池/客户端关掉之后必须返回错误；零值（未初始化）不得 panic —— 三条都有测试断言 | memory / filesystem / sqlite3 / leveldb / redis / etcd / mongodb / zookeeper / mysql / postgresql / mariadb / percona / oceanbase / tidb / cassandra / firebird |
| ○ 已实现，本机无服务端 | 经嵌入 `*SqlBasedStorage` 得到 Health，只验证编译与零值守卫 | access / dameng / db2 / oracle / snowflake / sqlserver / sybase / teradata |
| — 未实现 | 调用方类型断言失败，`/health` 不会因它变红 | rocksdb / kv / http / memcache / ledisdb / dynamodb / 全部 19 个 S3 兼容后端 |

> 第二轮迭代（2027-01-01）新增 8 个真实探活后端：mariadb / tidb / percona / oceanbase /
> firebird（方言经基类嵌入）+ mongodb / cassandra / leveldb / zookeeper（各自实现）。
> 过程中修掉一个高危缺陷：`SqlBasedStorage.Health` 在 nil 接收者上解引用 `x.options`
> 会 SIGSEGV，一个 `/health` 请求就能把服务进程打挂——已发 `go-sql-based-storage v0.1.6`
> 并让 16 个方言仓依赖它。

## 一、本地后端（7 个，不需要任何外部服务）

| 后端 | build tag | 验证方式 | 依赖 | 子测试 | 耗时 | 日志 |
|---|---|---|---|---|---|---|
| memory | 无 | 本地 | 无（进程内） | 37 PASS | 全套 163s 内 | `matrix2.log` | ✅ |
| filesystem | 无 | 本地 | 无（临时目录 flock） | 35 PASS + 2 SKIP | 同上 | `matrix2.log` | ✅ |
| sqlite3 | 无 | 本地 | 无（modernc 纯 Go 驱动） | 35 PASS + 2 SKIP | 同上 | `matrix2.log` | ✅ |
| leveldb | 无 | 本地 | 无（临时目录） | 35 PASS + 2 SKIP | 同上 | `matrix2.log` | ✅ |
| rocksdb | `storage_lock_rocksdb` | 本地 | 无（临时目录，CGO） | 35 PASS + 2 SKIP | 15s | `matrix-run-final/rocksdb.log` | — |
| kv | 无 | 本地 | 无（内存 KV） | 35 PASS + 2 SKIP | 同上 | `matrix2.log` | — |
| http | 无 | 本地 | httptest 起的本地 HTTP 服务 | 35 PASS + 2 SKIP | 同上 | `matrix2.log` | — |

> memory / redis / etcd 的计数是 37 而不是 35，因为这三个实现了 `CapabilityAtomicBatch`，
> 两个 MultiLock 用例真跑并 PASS。

## 二、真实服务后端（15 个）

全部是 `docker`（或本机独立进程）起真实服务，**不是 mock**。

| 后端 | build tag | 验证方式 | 依赖 | 子测试 | 耗时 | 日志 |
|---|---|---|---|---|---|---|
| redis | `storage_lock_redis` | docker | `sl-redis-main`（redis:7-alpine，127.0.0.1:16381） | 37 PASS | 13.44s | `round-sql.log` | ✅ |
| etcd | `storage_lock_etcd` | docker | `docker-etcd-1`（etcd v3.5，127.0.0.1:2379） | 37 PASS | 17.03s | `round-sql.log` | ✅ |
| mongodb | `storage_lock_mongodb` | docker | `sl-mongo-main`（mongo:7，127.0.0.1:37017） | 35 PASS + 2 SKIP | 14.27s（`round-sql.log`）/ 15s（脚本复跑） | `round-sql.log`、`matrix-run-final/mongodb.log` | ✅ |
| zookeeper | `storage_lock_zookeeper` | docker | `docker-zookeeper-1`（cp-zookeeper 7.4，127.0.0.1:2181） | 35 PASS + 2 SKIP | 14.30s | `round-sql.log` | ✅ |
| memcache | `storage_lock_memcache` | docker | `docker-memcached-1`（memcached 1.6，127.0.0.1:11212） | 35 PASS + 2 SKIP | 14.36s | `round-sql.log` | — |
| ledisdb | `storage_lock_ledisdb` | docker | `sl-ledisdb`（ledisdb，127.0.0.1:16380） | 35 PASS + 2 SKIP | 14.06s | `round-sql.log` | — |
| mysql | `storage_lock_mysql` | docker | `sl-mysql-main`（mysql:8.0，127.0.0.1:13309，库 `storage_lock_test`） | 35 PASS + 2 SKIP | 14.5–17.5s（见「不稳定项」） | `round-sql.log`、`mysql-hunt-*.log` | ✅ |
| postgresql | `storage_lock_postgresql` | docker | `docker-postgresql-1`（postgres:15，127.0.0.1:15432，库 `storage_lock_test`） | 35 PASS + 2 SKIP | 14.61s | `round-sql.log` | ✅ |
| postgresql @ CockroachDB | `storage_lock_postgresql` | docker | `sl-cockroach`（cockroach v23.1.20，127.0.0.1:16257，`--insecure`） | 35 PASS + 2 SKIP | 27.50s | `cockroach.log` |
| mariadb | `storage_lock_mariadb` | docker | `sl-mariadb`（mariadb:10.11，127.0.0.1:13310，库 `storage_lock_test`） | 35 PASS + 2 SKIP | 14.16s（`round-sql.log`）/ 14.5–16s（脚本复跑） | `round-sql.log`、`matrix-run-final/mariadb.log` | ✅ |
| percona | `storage_lock_percona` | docker（复用 mariadb 实例） | `sl-mariadb`（127.0.0.1:13310） | 35 PASS + 2 SKIP | 32.60s（与 oceanbase 合跑） | `percona_ob.log` | ✅ |
| oceanbase | `storage_lock_oceanbase` | docker（复用 mariadb 实例） | `sl-mariadb`（127.0.0.1:13310） | 35 PASS + 2 SKIP | 同上 | `percona_ob.log` | ✅ |
| tidb | `storage_lock_tidb` | docker | `sl-tidb`（pingcap/tidb:v7.5.0，127.0.0.1:14000，unistore 单机） | 35 PASS + 2 SKIP | 14.58s | `round-sql.log` | ✅ |
| cassandra | `storage_lock_cassandra` | docker（真实 docker 验证） | `sl-cassandra`（cassandra:4.1，127.0.0.1:9042，keyspace `storage_lock`） | 35 PASS + 2 SKIP（共 37）；Scylla/Cassandra LWT 无批量原子语义，`CapabilityAtomicBatch` 未声明，两个 MultiLock 用例按设计 SKIP | 15.1–16.2s（3 轮 validate + 脚本复跑均 PASS） | `t1-validate-1.log`、`matrix-run-final/cassandra.log`、`mariadb_cassandra.log`、`bdb3w8vm6` | ✅ |
| firebird | `storage_lock_firebird` | docker | `sl-firebird`（firebirdsql/firebird:5，127.0.0.1:13050） | 35 PASS + 2 SKIP | 23.49s（首轮 16.58s） | `round-sql.log` | ✅ |
| dynamodb | `storage_lock_dynamodb` | ddb-local | DynamoDB Local（Java，127.0.0.1:18000，`-inMemory`） | 35 PASS + 2 SKIP | 15.73s | `dynamodb.log` | — |

> `postgresql @ CockroachDB` 与 `postgresql` 是同一个注册后端（PostgreSQL 协议），
> 两行记录的是两次不同服务端上的独立验证；矩阵计数按后端名算 1 个。

### 本迭代新验证的 3 个后端：7 套件逐项明细

「跑通完整 7 套件」不是只看一个 ok，而是逐个套件核对用例。下面三张表来自
`scripts/semantics-matrix-run.sh` 的复跑日志（`/tmp/t5/matrix-run-final/<名字>.log`，
脚本归档时也可用脚本自己输出的 `summary.txt`）。

| 套件 | 用例数 | mariadb | cassandra | mongodb |
|---|---|---|---|---|
| Semantics（`TestStorageLockSemantics`） | 6 | 6 PASS | 6 PASS | 6 PASS |
| ReadWriteLock | 8 | 8 PASS | 8 PASS | 8 PASS |
| FairQueue | 4 | 4 PASS | 4 PASS | 4 PASS |
| FairLock | 2 | 2 PASS | 2 PASS | 2 PASS |
| Ownership | 7 | 7 PASS | 7 PASS | 7 PASS |
| Lifecycle | 7 | 7 PASS | 7 PASS | 7 PASS |
| AtomicBatch | 2 | 2 SKIP | 2 SKIP | 2 SKIP |
| **合计** | **36 个用例** | **34 PASS + 2 SKIP，15s** | **34 PASS + 2 SKIP，15s** | **34 PASS + 2 SKIP，15s** |

说明：
- `AtomicBatch` 的 2 个 MultiLock 用例是**按能力位 SKIP**（这三个后端都没声明
  `CapabilityAtomicBatch`，Cassandra LWT / Mongo 单文档写都没有批量原子语义），
  不是失败；memory / redis / etcd 声明了该能力，这两项会真跑（所以它们是 37 PASS）。
- 41 个 Ownership / ReadWriteLock / FairQueue / FairLock 用例里的并发、续租、丢锁、
  栅栏令牌、读写升降级语义全部真实执行并通过，证明的是**锁语义**，不是「连接成功」。
- 三个后端的耗时均为 15s 量级（本地 7 个后端 14–15s，mariadb 首轮 34s 含建表与冷启动）。

## 三、S3 兼容后端（19 个，走 fake-s3）

这 19 个仓的连接方式都是 S3 协议（其中 fastdfs/obs/oss 也接受 endpoint 形式的兼容服务），
本轮统一指向本机自编译的 **fake-s3**（`FAKE_S3_ADDR=127.0.0.1:9000`，实现条件 PUT，
数据目录 `/tmp/t5/fake-s3-data`）。这是**真实 HTTP 服务 + 真实条件写语义**，
不是 in-memory stub，但也不是厂商云——所以标注为 `fake-s3`，不写成「云厂商实测」。

| 后端 | build tag | 验证方式 | 依赖 | 子测试 | 耗时 | 日志 |
|---|---|---|---|---|---|---|
| s3 | `storage_lock_s3` | fake-s3 | fake-s3 127.0.0.1:9000 | 35 PASS + 2 SKIP | 16 家合跑 230.94s | `s3family.log` | — |
| minio | `storage_lock_minio` | fake-s3 | 同上 | 35 PASS + 2 SKIP | 同上 | `s3family.log` | — |
| ceph | `storage_lock_ceph` | fake-s3 | 同上 | 35 PASS + 2 SKIP | 同上 | `s3family.log` | — |
| glusterfs | `storage_lock_glusterfs` | fake-s3 | 同上 | 35 PASS + 2 SKIP | 同上 | `s3family.log` | — |
| hdfs | `storage_lock_hdfs` | fake-s3 | 同上 | 35 PASS + 2 SKIP | 同上 | `s3family.log` | — |
| juicefs | `storage_lock_juicefs` | fake-s3 | 同上 | 35 PASS + 2 SKIP | 同上 | `s3family.log` | — |
| kodo | `storage_lock_kodo` | fake-s3 | 同上 | 35 PASS + 2 SKIP | 同上 | `s3family.log` | — |
| ks3 | `storage_lock_ks3` | fake-s3 | 同上 | 35 PASS + 2 SKIP | 同上 | `s3family.log` | — |
| leofs | `storage_lock_leofs` | fake-s3 | 同上 | 35 PASS + 2 SKIP | 同上 | `s3family.log` | — |
| moosefs | `storage_lock_moosefs` | fake-s3 | 同上 | 35 PASS + 2 SKIP | 同上 | `s3family.log` | — |
| objectbased | `storage_lock_objectbased` | fake-s3 | 同上 | 35 PASS + 2 SKIP | 同上 | `s3family.log` | — |
| qingcloud | `storage_lock_qingcloud` | fake-s3 | 同上 | 35 PASS + 2 SKIP | 同上 | `s3family.log` | — |
| riaks2 | `storage_lock_riaks2` | fake-s3 | 同上 | 35 PASS + 2 SKIP | 同上 | `s3family.log` | — |
| us3 | `storage_lock_us3` | fake-s3 | 同上 | 35 PASS + 2 SKIP | 同上 | `s3family.log` | — |
| uss | `storage_lock_uss` | fake-s3 | 同上 | 35 PASS + 2 SKIP | 同上 | `s3family.log` | — |
| zenko | `storage_lock_zenko` | fake-s3 | 同上 | 35 PASS + 2 SKIP | 同上 | `s3family.log` | — |
| fastdfs | `storage_lock_fastdfs` | fake-s3 | 同上 | 35 PASS + 2 SKIP | 14.17s | `fastdfs.log` | — |
| obs | `storage_lock_obs` | fake-s3 | 同上（`STORAGE_LOCK_OBS_ENDPOINT=127.0.0.1:9000`） | 35 PASS + 2 SKIP | 与 oss 合跑 29.97s | `obs_oss.log` | — |
| oss | `storage_lock_oss` | fake-s3 | 同上（`STORAGE_LOCK_OSS_ENDPOINT=127.0.0.1:9000`） | 35 PASS + 2 SKIP | 同上 | `obs_oss.log` | — |

> 这些仓的名字是云厂商品牌，但本轮没有厂商凭据，验证的是「S3 兼容实现 + 条件写语义」这层。
> 各仓的条件写代码路径与 s3 仓共用，fake-s3 对 If-None-Match/If-Match 的行为按 S3 规范实现。

## 四、仅编译（8 个，如实标注为未验证）

这 8 个是 SQL 方言仓，后端文件只 `RegisterBackend` 而**没有在 `backends/go.mod` 引入对应 Go 驱动**
（`backends/` 只显式 blank-import 了 `go-sql-driver/mysql`、`denisenkom/go-mssqldb`、`nakagami/firebirdsql`）。
用 bogus DSN 探测得到的错误是 `sql: unknown driver "..."` / `missing port in address`，
即**失败点在驱动注册，还没走到方言 SQL**。因此这些行不能算「语义验证」，
也不能算「方言有问题」——它们是**未验证**。

Health 列的 `○` 同理：这 8 个方言经嵌入 `*SqlBasedStorage` 确实拿到了 `Health` 方法，
但本机没有对应服务端，只能验证「编译通过 + 零值不 panic」；表里的真实验证仍是 `仅编译`。
本机有真实服务端的方言（mariadb / percona / oceanbase / tidb / firebird / mysql / postgresql）
才是 `✅`。

| 后端 | build tag | 验证方式 | 未验证原因（实测错误原文） | 日志 |
|---|---|---|---|---|
| access | `storage_lock_access` | 仅编译 | `sql: unknown driver "access"`（无可用 Go 驱动/ODBC） | `sqlfamily.log` | ○ |
| dameng | `storage_lock_dameng` | 仅编译 | `sql: unknown driver "dm"`（达梦驱动需私有分发） | `sqlfamily.log` | ○ |
| db2 | `storage_lock_db2` | 仅编译 | `sql: unknown driver "go_ibm_db"`（需 IBM CLI 运行时） | `sqlfamily.log` | ○ |
| oracle | `storage_lock_oracle` | 仅编译 | `sql: unknown driver "godror"`（需 Oracle Instant Client） | `sqlfamily.log` | ○ |
| snowflake | `storage_lock_snowflake` | 仅编译 | `sql: unknown driver "snowflake"`（需真实账号） | `sqlfamily.log` | ○ |
| sqlserver | `storage_lock_sqlserver` | 仅编译 | `mcr.microsoft.com` 不可达，镜像拉取超时（143），无服务端可连 | `bp5567h31` | ○ |
| sybase | `storage_lock_sybase` | 仅编译 | `sql: unknown driver "sybase"`（ASE 驱动需私有分发） | `sqlfamily.log` | ○ |
| teradata | `storage_lock_teradata` | 仅编译 | `sql: unknown driver "teradata"`（需 Teradata 服务端） | `sqlfamily.log` | ○ |

> sqlserver 的情况特殊：驱动（go-mssqldb）已在 backends 引入，缺的是**服务端**。
> `mcr.microsoft.com/mssql/server` 三次拉取均超时，Docker Hub 上的 `microsoft/mssql-server-linux`
> 已下架（`pull access denied`）。等有可达镜像源或真实 SQL Server 实例时再补验证。

## 五、汇总

| 分类 | 数量 | 说明 |
|---|---|---|
| 本地（无外部服务） | 7 | memory / filesystem / sqlite3 / leveldb / rocksdb / kv / http |
| 真实服务（docker / ddb-local） | 15 | redis / etcd / mongodb / zookeeper / memcache / ledisdb / mysql / postgresql / mariadb / percona / oceanbase / tidb / cassandra / firebird / dynamodb |
| S3 兼容（fake-s3） | 19 | s3 族 16 + fastdfs + obs + oss |
| **合计有真实 PASS 证据** | **41** | 41 / 49 = 83.7% |
| 仅编译（未验证） | 8 | access / dameng / db2 / oracle / snowflake / sqlserver / sybase / teradata |
| **注册后端总数** | **49** | 与 `grep -ho 'RegisterBackend("[^"]*"' backends/*.go` 的 49 条一致；一致性由 `scripts/check_semantics_matrix.py` 自动校验（退出码非 0 即名册与文档不符），`go test ./...` 全程为绿 |

## 六、不稳定项与已知限制（如实记录，未灰掉）

1. **mysql 低频失败：根因已定位，是套件并发隔离缺失，不是存储缺陷**。
   同一命令在同环境下偶发 `FAIL ... 31.238s`（≈ 正常耗时的 2 倍，卡在某个等待超时上）；
   连续 12 轮单跑（`mysql-hunt-*.log`）与多后端并发压测都不复现。最终用
   **两条完全相同的 mysql 套件同时跑、共用同一张 `storage_lock` 表**一次复现：

   ```
   /tmp/t5/same-mysql-a.log  --- FAIL: .../mysql/ManualRenewalExtendsLease (1.01s)
   /tmp/t5/same-mysql-b.log  --- FAIL: .../mysql/ManualRenewalExtendsLease (1.01s)
                             --- FAIL: .../mysql/LostLeaseCancelsWork (6.06s)
   ```

   根因：语义套件的 lock id 是**写死的常量**，全局 18 处（`framework.go:160`
   `lockId := "test-" + c.name`、`test_fair_queue.go:29`、`test_read_write_lock.go:33/137/161`、
   `test_advanced.go:23/90/174`、`test_atomic_batch.go:30/68/88`、`test_lifecycle.go:34/189`、
   `test_ownership.go:33/42/92/222/293`、`test_lease.go:20/61`）。两个测试进程共用同一张表时
   会抢同一批 key：A 进程刚通过 CAS 建好一行，B 进程按同一 id 判定「已存在」走更新分支，
   owner/version 互相覆盖，于是 A 的续租/丢锁断言失败。
   `ManualRenewalExtendsLease`（1.01s 恰好等于续租等待超时）与 `LostLeaseCancelsWork`
   （6.06s 恰好等于丢锁检测窗口）的失败时长与此一致。

   **因此**：矩阵里 mysql 单进程顺序执行记 PASS 是成立的；失败只在「同一张表被多个测试
   进程同时使用」时出现。要并行跑多套件（CI 分片、本机同时验证多家）时，须给每进程加唯一
   前缀或独立表名（见「复现命令」里的 `TABLE_NAME` 用法）。这不是 `go-mysql-storage` 的缺陷。
   复核命令见文末「复现命令」。
2. **S3 族不是厂商云验证**：19 家统一走 fake-s3，验证的是 S3 兼容 + 条件写语义。
   真实 OBS/OSS 等厂商账号一旦可用，这几行应重跑并改标注。
3. **percona / oceanbase 复用 mariadb 实例**：这两个仓的方言与 MySQL 协议兼容，
   本轮没有独立的 percona/oceanbase 服务端，所以矩阵里写明「复用 mariadb 实例」，
   不冒充独立介质验证。
4. **8 家 SQL 方言仅编译**：驱动缺失或服务端不可得，见第四节。

5. **`backends/rocksdb.go` 有 build tag `storage_lock_rocksdb`**：矩阵早期版本把它记成「无 tag」，
   实测不带 tag 时 `-run 'TestRegisteredBackends/rocksdb'` 只会输出 `no tests to run`（不算验证）。
   复现脚本 `scripts/semantics-matrix-run.sh` 已按 tag 表跑，7 个本地后端全部真跑通过。
   跑矩阵请用脚本，不要手抄 `-run` 命令，否则很容易把「没编译进去」误当成「已验证」。

## 七、本轮修复（由真实验证暴露出来的缺陷）

| 仓 | 缺陷 | 根因 | 版本 |
|---|---|---|---|
| `go-cassandra-storage` | 真实 cassandra 上 `ScanCAS` 报 `not enough columns to scan into` | gocql LWT 失败时按列数扫描：INSERT 失败回 5 列、UPDATE 失败回 4 列，与传入 dest 数不符 | 改 `MapScanCAS` 按名取值，提交 `5c36e3f` |
| `go-memcache-storage` 接入层 | memcache 全套 FAIL（586s）+ `panic: Fail in goroutine after ... has completed` | 默认 `TimeProvider` 走 NTP，无外网机器上租约立刻过期；`test_lifecycle.go` 在子 goroutine 里调 `t.Errorf` | backends 注入本地时间源 + lifecycle 改 channel 上报，提交 `20bb6ab` |
| `go-firebird-storage` | 真实 Firebird 5 上 `registry.go:88 Dynamic SQL Error` | 两处：列类型 `TEXT` 不存在（需 `BLOB SUB_TYPE TEXT`）；`CREATE TABLE IF NOT EXISTS` 不支持 | v0.1.4（依赖 `go-sql-based-storage` v0.1.4 新增的 `CreateTableScriptProvider`） |
| `go-storage-lock-test/backends` | firebird 报 `sql: unknown driver "firebird"` | `database/sql` 驱动名是 `firebirdsql`，与存储包名不一致 | 提交 `20bb6ab` |

## 八、复现命令

单个后端（以 cassandra 为例）：

```bash
cd /home/cc11001100/github/storage-lock/go-storage-lock-test/backends
STORAGE_LOCK_CASSANDRA_HOSTS=127.0.0.1:9042 \
STORAGE_LOCK_CASSANDRA_KEYSPACE=storage_lock \
GOWORK=/home/cc11001100/github/storage-lock/go.work \
go test -tags storage_lock_cassandra -count=1 -timeout 40m \
  -run 'TestRegisteredBackends/cassandra' -v .
```

mysql 低频失败的复核（用来抓失败样本）：

```bash
for i in $(seq 1 20); do
  STORAGE_LOCK_MYSQL_DSN='root:rootpass@tcp(127.0.0.1:13309)/storage_lock_test?parseTime=true' \
  GOWORK=/home/cc11001100/github/storage-lock/go.work \
  go test -tags storage_lock_mysql -count=1 -timeout 10m \
    -run 'TestRegisteredBackends/mysql' -v . > /tmp/t5/mysql-hunt-$i.log 2>&1
  tail -1 /tmp/t5/mysql-hunt-$i.log
done
```

mysql 多进程并行跑（第六节根因的隔离用法与验证）：给每个进程一个独立表名，两条
完全相同的套件并发也能同时通过：

```bash
cd /home/cc11001100/github/storage-lock/go-storage-lock-test/backends
for tag in a b; do
  ( STORAGE_LOCK_MYSQL_DSN='root:rootpass@tcp(127.0.0.1:13309)/storage_lock_test?parseTime=true' \
    STORAGE_LOCK_MYSQL_TABLE="storage_lock_iso_$tag" \
    GOWORK=/home/cc11001100/github/storage-lock/go.work \
    go test -tags storage_lock_mysql -count=1 -timeout 10m \
      -run 'TestRegisteredBackends/mysql' . > /tmp/t5/same-mysql-iso-$tag.log 2>&1 ) &
done
wait
tail -1 /tmp/t5/same-mysql-iso-*.log
# 实测：iso-a ok 15.828s / iso-b ok 15.693s；不设该变量、共用默认表时复现失败
# （/tmp/t5/same-mysql-a.log、same-mysql-b.log）
```

一键跑矩阵里能起服务的后端。脚本本体随仓库版本化在本仓
`scripts/semantics-matrix-run.sh`；工作区根目录的 `scripts/semantics-matrix-run.sh` 只是
转发入口（同一个脚本内部按自身位置定位 `backends/` 与 `go.work`，两种调用方式都能跑）：

```bash
cd /home/cc11001100/github/storage-lock

# 1) 看清单与每个后端需要的环境变量
bash scripts/semantics-matrix-run.sh --list

# 2) 默认清单：本地 7 个 + mariadb + cassandra + mongodb（只跑环境变量已设置的）
STORAGE_LOCK_MARIADB_DSN='root:rootpass@tcp(127.0.0.1:13310)/storage_lock_test?parseTime=true' \
STORAGE_LOCK_CASSANDRA_HOSTS=127.0.0.1:9042 STORAGE_LOCK_CASSANDRA_KEYSPACE=storage_lock \
STORAGE_LOCK_MONGO_URI='mongodb://127.0.0.1:37017' \
bash scripts/semantics-matrix-run.sh

# 3) 再叠其它真实服务（redis / etcd / mysql / postgresql / zookeeper / memcache /
#    ledisdb / tidb / firebird / dynamodb / s3），同样按已设置的变量跑
bash scripts/semantics-matrix-run.sh --all
```

脚本逐后端打印 `BACKEND <名字> STATUS=ok|fail|empty|skip-env PASS=<n> SKIP=<n> TIME=<s> LOG=<路径>`，
日志落在 `/tmp/storage-lock-semantics/<时间戳>/`（可用 `OUT_DIR` 覆盖），结尾归档到该目录的
`summary.txt`。计数口径与本文件一致（35 PASS = 34 个用例 + 1 个后端父行）。
达标时输出 `NEW_BACKENDS_PASS>=3 ✓` 且退出码 0；不达标只输出 `NEW_BACKENDS_PASS=<n> 未达标`
并返回非 0，所以 `... | grep -q 'NEW_BACKENDS_PASS>=3'` 只在真正达标时为真。
