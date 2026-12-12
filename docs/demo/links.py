"""Check local Markdown paths and anchors, including each linked walkthrough."""
import re
from functools import cache
from pathlib import Path
from urllib.parse import unquote, urlsplit

ROOT = Path(__file__).resolve().parents[2]


@cache
def anchors(path):
    if path.is_dir():
        path = path / "README.md"
    text = path.read_text()
    result = set(re.findall(r'<a\s+(?:name|id)="([^"]+)"', text))
    for heading in re.findall(r"^#{1,6}\s+(.+)$", text, re.MULTILINE):
        result.add(re.sub(r"[^\w -]", "", heading.lower()).strip().replace(" ", "-"))
    return result


def broken(path, link):
    u = urlsplit(link)
    if u.scheme or u.netloc:
        return False
    target = (path.parent / unquote(u.path)).resolve() if u.path else path
    if not target.is_relative_to(ROOT) or not target.exists():
        return True
    return (u.fragment and target.suffix == ".md" and unquote(u.fragment) not in anchors(target))


def main():
    count = 0
    problems = []
    for path in [ROOT / "readme.md", *sorted((ROOT / "docs").rglob("*.md"))]:
        fenced = False
        for line_number, line in enumerate(path.read_text().splitlines(), 1):
            if line.strip().startswith("```"):
                fenced = not fenced
            if fenced:
                continue
            for match in re.finditer(r'\]\(([^()\s]+)\)|(?:href|src)="([^"]+)"', line):
                link = match.group(1) or match.group(2)
                if urlsplit(link).scheme:
                    continue
                if broken(path, link):
                    problems.append(f"{path.relative_to(ROOT)}:{line_number} broken link {link}")
                count += 1
    if problems:
        raise SystemExit("\n".join(problems))
    print(f"Checked {count} local documentation links")


if __name__ == "__main__":
    main()
