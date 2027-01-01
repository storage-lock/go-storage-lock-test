#!/usr/bin/env python3
"""校验 docs/ops/SEMANTICS_MATRIX.md 与 backends 注册名单是否一致。

用法（在 go-storage-lock-test 仓根执行）：
    python3 scripts/check_semantics_matrix.py [-v]

检查项：
  1. backends/*.go 里 RegisterBackend("...") 的名字集合（去重后）全部出现在
     docs/ops/SEMANTICS_MATRIX.md 的表格行里（计数按后端名算，postgresql 的
     CockroachDB 二次验证只算一行）。
  2. 文档里出现的后端行没有凭空多出来的名字（不在注册名单里的名字视为笔误）。
  3. 每个后端行都写了「验证方式」列（本地 / docker / fake-s3 / ddb-local / 仅编译），
     不允许空着或写「已支持」这类无依据的说法。
  4. 每个后端行的最后一列是「Health」列，取值只能是 ✅（有真实探活测试）/ ○（已实现但
     本机无服务端，仅编译与零值守卫）/ —（未实现）。不允许留空或写「已支持」「TODO」。

退出码 0 表示一致；任何不一致打印明细并返回 1。
"""

import re
import sys
from pathlib import Path

REPO = Path(__file__).resolve().parent.parent
BACKENDS_DIR = REPO / "backends"
DOC = REPO / "docs" / "ops" / "SEMANTICS_MATRIX.md"

VALID_MODES = ("本地", "docker", "fake-s3", "ddb-local", "仅编译")
VALID_HEALTH = ("✅", "○", "—")


def registered_names() -> list[str]:
    names = []
    for path in sorted(BACKENDS_DIR.glob("*.go")):
        text = path.read_text(encoding="utf-8")
        for m in re.finditer(r'RegisterBackend\("([^"]+)"', text):
            names.append(m.group(1))
    return sorted(set(names))


def doc_rows() -> dict[str, str]:
    """返回 {后端名: 整行}，只取表格里首列就是后端名的行。"""
    rows: dict[str, str] = {}
    for line in DOC.read_text(encoding="utf-8").splitlines():
        if not line.startswith("| "):
            continue
        cols = [c.strip() for c in line.strip().strip("|").split("|")]
        if len(cols) < 4:
            continue
        name = cols[0].strip("` ")
        if not name or name in ("后端", "合计", "注册后端总数", "真实服务（docker / ddb-local）",
                                "S3 兼容（fake-s3）", "本地（无外部服务）", "**合计有真实 PASS 证据**",
                                "**注册后端总数**"):
            continue
        if not re.fullmatch(r"[a-z0-9_]+", name):
            continue
        rows[name] = line
    return rows


def main() -> int:
    verbose = "-v" in sys.argv
    reg = registered_names()
    rows = doc_rows()
    problems = []

    missing = [n for n in reg if n not in rows]
    if missing:
        problems.append(f"文档缺少这些已注册后端：{', '.join(missing)}")

    extra = [n for n in rows if n not in reg]
    if extra:
        problems.append(f"文档里出现未注册的后端名：{', '.join(extra)}")

    for name, line in rows.items():
        cols = [c.strip() for c in line.strip().strip("|").split("|")]
        mode = cols[2]
        if not any(v in mode for v in VALID_MODES):
            problems.append(f"{name} 的验证方式列无法识别：{mode!r}")
        health = cols[-1]
        if health not in VALID_HEALTH:
            problems.append(f"{name} 的 Health 列无法识别：{health!r}（只允许 ✅ / ○ / —）")

    print(f"注册后端（去重）：{len(reg)} 个；文档后端行：{len(rows)} 行")
    if verbose:
        for n in reg:
            print(f"  {n:10s} {rows.get(n, '<缺失>')[:120]}")

    if problems:
        print("\n不一致：")
        for p in problems:
            print(f"  - {p}")
        return 1

    by_health: dict[str, int] = {}
    for name, line in rows.items():
        by_health[line.strip().strip("|").split("|")[-1].strip()] = by_health.get(line.strip().strip("|").split("|")[-1].strip(), 0) + 1
    print("Health 列分布：" + "，".join(f"{k} {v} 个" for k, v in sorted(by_health.items())))
    print("OK：注册名单 {0}/{0} 与文档一致，验证方式列与 Health 列都有依据。".format(len(reg)))
    return 0


if __name__ == "__main__":
    sys.exit(main())
