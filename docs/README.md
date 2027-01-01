# 文档索引

`docs/` 根目录只放本索引；具体文档按类别放在子目录里。

| 类别 | 目录 | 说明 |
|---|---|---|
| 运维 / 验证记录 | [`ops/`](ops/) | 真实环境下的验证结果、语义矩阵、复现步骤 |

## ops

- [`ops/SEMANTICS_MATRIX.md`](ops/SEMANTICS_MATRIX.md) — 49 个注册后端逐个的真实验证状态（哪些在真实服务上跑过完整锁语义套件、哪些只是编译通过）、各后端的 `HealthCheckable` 探活落地情况（第〇节：16 个后端有真实探活测试）、本轮由验证暴露并修复的缺陷、以及已知的不稳定项与复现命令。名册一致性由 [`scripts/check_semantics_matrix.py`](../scripts/check_semantics_matrix.py) 自动校验。
