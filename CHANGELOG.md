# Changelog

## Unreleased

- ci: workflow 改用 `go-version-file` 读取 go.mod 的 Go 版本，不再写死 1.23/1.25
- ci: workflow 增加每周 `schedule` 触发（周一 03:00 UTC），上游依赖发新版后可自动发现下游退化

## v0.1.3
_发布日期：2026-12-30_

### 修复

- `run-all.sh` 现在真正跑 49 个注册后端：此前只执行 `go test .`（根模块），
  而注册后端都在嵌套模块 `backends/` 里，从未被跑到（`-run TestRegisteredBackends` 实测
  `no tests to run`）。改为两段执行并在末尾打印 49 个后端的覆盖清单。
- `backends/` 补全 `go.sum` 与 sqlite 驱动，`GOWORK=off go build ./...` 不再
  `missing go.sum entry`；sqlite3 后端在纯 Go 构建下也能跑（modernc 驱动别名注册）。
- 嵌套模块 `backends/`、`integration/` 的 go.mod 跟上框架自身版本（`go-storage-lock-test v0.1.2→v0.1.3`、
  `go-storage v0.1.0→v0.2.0`、`go-storage-lock v0.1.0→v0.3.8`），`GOWORK=off go test ./...`
  在三个模块各自可跑。
- 注册后端漏跑第 7 个语义套件 `TestStorageLock_AtomicBatchSemantics`（`registry.go` 只挂 6 个），
  现 memory/filesystem/kv/leveldb/http/sqlite3 的 `MultiLockAllOrNothing` /
  `MultiLockReleaseIsAtomic` 都会真实执行。

### 构建

- 依赖升到 `go-storage v0.2.0`、`go-storage-lock v0.3.8`，`backends/` 与 `integration/`
  两个嵌套模块同步。

## v0.1.0
_发布日期：2026-11-18_

- feat: 语义套件直接覆盖 FairLock 互斥
- chore: 补 MIT LICENSE
- build: 升级依赖到 go-storage/go-storage-lock v0.1.0

## v0.0.3
_发布日期：2026-10-24_

- build: track public module checksums
- ci: run public core suite without nested module discovery
- build: split private storage integration module

## v0.0.2
_发布日期：2026-10-23_

- ci: avoid private sibling repository clones
- ci: authenticate private sibling clones
- ci: fix sibling repository paths
- ci: use published storage modules
- build: drop private storage local replaces
- ci: authenticate sibling repository clones
- ci: fix sibling checkout repository paths
- build: update storage lock test dependencies
- test: 15家存储语义套件适配 + watchdog 阻塞修复 + CI

## v0.0.1
_发布日期：2026-10-12_

- build: 依赖改为已发布版本，移除本地 replace

## v0.1.2
_发布日期：2026-12-30_

- build: go mod tidy 同步 go-storage-lock v0.1.0
- fix(test): 租期基线集中到 `TestLockOptions`（默认 3s，可用 `STORAGE_LOCK_TEST_LEASE`
  放大），刷新间隔按核心要求的余量 `max(1s, 租期/3)` 精确收敛。此前
  test_lease/test_ownership/test_advanced/test_fencing/test_tombstone/chaos 与
  integration 的 12 个 factory 各自散落 3s/4.5s/2.2s 的硬编码，慢介质上会误判超时；
  放大到 8s 时旧的 `refresh = lease/3` 还会因纳秒取整卡在余量校验边界上。
- feat(docker): fake-s3 默认只绑 `127.0.0.1:9000`（`FAKE_S3_ADDR` 可覆盖），
  不再默认对 `0.0.0.0` 监听；文档同步更新。

