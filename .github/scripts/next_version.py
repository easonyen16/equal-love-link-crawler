"""印出最新 v* tag 之後的下一個 vX.Y.Z；不需要發版時什麼都不印。

變更是最新 tag 之後 main 上的 first-parent commit：PR 的 merge commit 看 PR 標題
（"Merge pull request ..." 的下一行），直接 push 的看 commit 標題。依 Conventional Commits：

  破壞性變更（type! 或 BREAKING CHANGE）  -> major
  feat                                   -> minor
  fix、perf、refactor                     -> patch
  chore（含 chore(deps)）、ci、docs、test… -> 不發版

用法：python3 next_version.py [ref]   （ref 預設 HEAD）
"""

import re
import subprocess
import sys

TYPE = re.compile(r"^(?P<type>\w+)(?:\((?P<scope>[^)]*)\))?(?P<bang>!)?:\s")


def git(*args: str) -> str:
    return subprocess.run(["git", *args], check=True, capture_output=True, text=True).stdout


def latest_tag(ref: str) -> str | None:
    tags = [t for t in git("tag", "--merged", ref, "--list", "v*", "--sort=-v:refname").split() if re.fullmatch(r"v\d+\.\d+\.\d+", t)]
    return tags[0] if tags else None


def titles(since: str | None, ref: str) -> list[str]:
    rng = f"{since}..{ref}" if since else ref
    out = []
    for record in git("log", "--first-parent", "--format=%B%x00", rng).split("\0"):
        lines = [l for l in record.strip().splitlines() if l.strip()]
        if not lines:
            continue
        if lines[0].startswith("Merge pull request") and len(lines) > 1:
            out.append("\n".join(lines[1:]))
        else:
            out.append("\n".join(lines))
    return out


def bump_of(message: str) -> int:
    """3 major、2 minor、1 patch、0 不發版。"""
    m = TYPE.match(message)
    if not m:
        return 0
    if m["bang"] or "BREAKING CHANGE" in message:
        return 3
    kind = m["type"].lower()
    if kind == "feat":
        return 2
    if kind in {"fix", "perf", "refactor"}:
        return 1
    return 0


def main() -> None:
    ref = sys.argv[1] if len(sys.argv) > 1 else "HEAD"
    tag = latest_tag(ref)
    bump = max((bump_of(t) for t in titles(tag, ref)), default=0)
    if bump == 0:
        return
    major, minor, patch = (int(x) for x in (tag or "v0.0.0")[1:].split("."))
    if bump == 3:
        print(f"v{major + 1}.0.0")
    elif bump == 2:
        print(f"v{major}.{minor + 1}.0")
    else:
        print(f"v{major}.{minor}.{patch + 1}")


if __name__ == "__main__":
    main()
