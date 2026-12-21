"""把 GitHub 自動產生的 release notes 依 PR 標題的 Conventional Commits 前綴分類。

用法：python3 release_notes.py [direct.tsv] < generated.md > notes.md
stdin 是 `releases/generate-notes` API 回傳的 body（每個 PR 一行
`* <title> by @<user> in <url>`）。保留作者，PR 改寫成 `[#123](url)` 連結
（Release 頁不會自動把完整網址縮成 #123），去掉 New Contributors 與自動開的版號 PR。
generate-notes 只列 PR；直接 push 到 main 的 commit 由 direct.tsv 補上
（每行 `<sha>\t<login>\t<subject>`），寫成短 sha 的 commit 連結。
"""

import re
import sys

# (標題, 對應的 type)；沒對到的歸到「其他」
SECTIONS = [
    ("✨ 新功能", {"feat"}),
    ("🐛 修正", {"fix"}),
    ("⚡ 改善", {"perf", "refactor"}),
    ("📦 依賴更新", {"deps"}),
]
OTHER = "🔧 其他"

PR_LINE = re.compile(r"^\* (?P<title>.+?) by (?P<author>@\S+) in (?P<url>https://\S+/pull/(?P<number>\d+))$")
REPO_URL = re.compile(r"(https://github\.com/[^/]+/[^/]+)/compare/")
TYPE = re.compile(r"^(?P<type>\w+)(?:\((?P<scope>[^)]*)\))?!?:\s*")


def classify(title: str) -> str:
    match = TYPE.match(title)
    if not match:
        return OTHER
    kind, scope = match["type"].lower(), (match["scope"] or "").lower()
    # chore(deps) / build(deps)（Dependabot）歸到依賴更新
    if scope == "deps":
        kind = "deps"
    for section, kinds in SECTIONS:
        if kind in kinds:
            return section
    return OTHER


def is_version_bump(title: str) -> bool:
    # 版號 PR（[ci skip] 或 chore: bump version）不列出
    return "[ci skip]" in title or re.match(r"^chore: bump version", title) is not None


def main() -> None:
    groups: dict[str, list[str]] = {}
    full_changelog = ""
    for line in sys.stdin.read().splitlines():
        if line.startswith("**Full Changelog**"):
            full_changelog = line.replace("**Full Changelog**", "**完整變更**")
            continue
        match = PR_LINE.match(line.strip())
        if not match:
            continue
        title = match["title"]
        if is_version_bump(title):
            continue
        groups.setdefault(classify(title), []).append(
            f"- {title} by {match['author']} in [#{match['number']}]({match['url']})"
        )

    repo = REPO_URL.search(full_changelog)
    if len(sys.argv) > 1 and repo:
        with open(sys.argv[1], encoding="utf-8") as direct:
            for line in direct:
                sha, login, subject = (line.rstrip("\n").split("\t", 2) + ["", ""])[:3]
                if not sha or not subject or is_version_bump(subject):
                    continue
                author = f" by @{login}" if login else ""
                link = f"[`{sha[:7]}`]({repo[1]}/commit/{sha})"
                groups.setdefault(classify(subject), []).append(f"- {subject}{author} in {link}")

    out = []
    for section in [s for s, _ in SECTIONS] + [OTHER]:
        if section in groups:
            out.append(f"## {section}")
            out.extend(groups[section])
            out.append("")
    if not out:
        out = ["沒有可列出的變更。", ""]
    if full_changelog:
        out.append(full_changelog)
    print("\n".join(out).rstrip())


if __name__ == "__main__":
    main()
