"""Check active product text, release templates and source for internal build history."""
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
ARCHIVE = {".prd/relay/ssot.md", ".prd/relay/loop.done.md"}
SKIP_DIRS = {".git", ".gradle", ".idea", ".worktrees", "__pycache__", "build", "out", "vendor"}
TEXT = {".md", ".txt", ".svg", ".xml", ".html", ".java", ".kt", ".go", ".cpp", ".h",
        ".c", ".s", ".py", ".sh", ".js", ".yml", ".yaml", ".properties", ".json", ".toml"}
RULES = {
    "numbered internal build": r"(?<![a-z])(?:previews?|pre[- ]?releases?|alpha|beta|rc|프리뷰|프리릴리[스즈]|미리보기|내부\s*빌드)[\s._#:/–-]*(?:v\s*)?\d",
    "pinned project asset": r"2lab-ai/zrelay/releases/(?:tag|download)/[^\s)]+|docs/preview\.svg",
    "historical install step": r"(?:upgrade|migrate|updating) from (?:an? |the )?(?:preview|earlier|previous|v?\d+\.)|install over (?:previews?|v?\d)|(?:구버전|이전\s*버전|예전\s*빌드).{0,20}(?:설치|업데이트|지원|호환)",
    "unsupported history": r"backwar[d]s?[- ]compatib(?:le|ility)|하위\s*호환|historical comparison|(?:existing|기존) zRelay Connect (?:users?|사용자)",
    "historical benchmark": r"git archive\s+v?\d+\.\d+|\bPREVIEW\d+\b",
}
PATTERNS = [(label, re.compile(pattern, re.I)) for label,pattern in RULES.items()]

def check(root):
    violations = []
    checked = 0
    for path in sorted(root.rglob("*")):
        rel = path.relative_to(root)
        if set(rel.parts).intersection(SKIP_DIRS) or rel.as_posix() in ARCHIVE:
            continue
        if path.is_symlink() or not path.is_file() or path.suffix.lower() not in TEXT:
            continue
        if path.resolve() == Path(__file__).resolve():
            continue
        checked += 1
        for number, line in enumerate(path.read_text(encoding="utf-8").splitlines(), 1):
            for label, pattern in PATTERNS:
                if pattern.search(line):
                    violations.append(f"{rel}:{number} · {label}")
                    break
    if violations:
        print(*violations, sep="\n", file=sys.stderr)
        sys.exit("Describe current behavior. Keep verified release-specific instructions in release notes.")
    if not checked:
        sys.exit("No product files found.")
    print(f"Product text PASS · {checked} files")
if __name__ == "__main__":
    check(ROOT)
