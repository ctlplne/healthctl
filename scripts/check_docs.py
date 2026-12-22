"""Check repository-relative Markdown links and heading fragments in tracked documents."""
import json
from pathlib import Path
import re
import subprocess
from urllib.parse import unquote, urlsplit


def headings(document):
    found = set()
    for line in re.findall(r"^#{1,6}\s+(.+)$", document, re.MULTILINE):
        base = "".join(c for c in line.lower() if c.isalnum() or c in "-_ ").replace(" ", "-")
        anchor = base
        suffix = 0
        while anchor in found:
            suffix += 1
            anchor = f"{base}-{suffix}"
        found.add(anchor)
    return found


REQUIRED_DOCS = ["docs/user-guide.md", "docs/operator-guide.md", "docs/verification-log.md", "CHANGELOG.md", "docs/decisions/README.md"]


def required_docs(root, tracked):
    errors = [f"missing required document {d}" for d in REQUIRED_DOCS if d not in tracked]
    readme = (root / "README.md").read_text()
    errors += [f"README.md does not link {d}" for d in REQUIRED_DOCS if d not in readme]
    decisions = [p for p in tracked if p.startswith("docs/decisions/") and p.endswith(".md") and not p.endswith("README.md")]
    if len(decisions) < 3:
        errors.append("docs/decisions needs at least three decision records")
    fresh = subprocess.run(["python3", "scripts/verification_log.py", "--check"], capture_output=True, text=True)
    if fresh.returncode != 0:
        errors.append((fresh.stdout or fresh.stderr).strip())
    return errors


# Check current product guidance. Preserve specifications, historical
# decision and incident records, and third-party legal source wording.
HISTORY = {
    "docs/legal-brief-india.md", "docs/history-gap-analysis.md", "docs/release.md",
    "docs/v1/runs.md", "docs/v1/live.md", "docs/v1/alignment.md", "docs/v1/safety.md",
}
STANDARD_NAMES = {
    "docs/abdm.md": ("| Patient | Patient |", "parts of Patient, Encounter"),
    "docs/ehr.md": ("launch/patient patient/Observation.rs", "/implementation-and-integration/patient-facing-apis"),
}


def wording_errors(name, source):
    if name not in {"README.md", "PRIVACY.md", "evaluation/README.md", "internal/clinical/POLICY.md"}:
        if not name.startswith("docs/") or name.startswith("docs/decisions/") or name in HISTORY:
            return []
    problems = []
    for number, text in enumerate(source.splitlines(), 1):
        for identifier in STANDARD_NAMES.get(name, ()):
            text = text.replace(identifier, "")
        if re.search(r"\bpatients?\b", text, re.IGNORECASE):
            problems.append(f"{name}:{number}: describe the person or role in product wording")
    return problems


def notice_errors(name, source, links):
    """The pre-login notices can only link to staged pages or HTTPS."""
    if name not in {"PRIVACY.md", "docs/use-notice.md"}:
        return []
    problems = []
    for match in re.finditer(r"\[[^]]+\]\(([^)]+)\)", source):
        target = match[1]
        href = links.get(target, target)
        if not (re.match(r"^/(?![/\\])", href) or href.startswith("https://")):
            number = 1 + source.count("\n", 0, match.start())
            problems.append(f"{name}:{number}: unsupported notice link {target}")
    return problems


def main():
    root = Path.cwd()
    tracked = set(subprocess.check_output(["git", "ls-files", "-z"]).decode().split("\0")[:-1])
    docs = {root / p: (root / p).read_text() for p in tracked if p.endswith(".md")}
    anchors = {path: headings(source) for path, source in docs.items()}
    errors = []
    count = 0
    links = json.loads((root / "web/notice-links.json").read_text())
    for path, source in docs.items():
        errors += notice_errors(path.relative_to(root).as_posix(), source, links)
        errors += wording_errors(path.relative_to(root).as_posix(), source)
        for number, line in enumerate(source.splitlines(), 1):
            for link in re.findall(r"\]\(([^)]+)\)", line):
                url = urlsplit(link.strip("<>"))
                if url.netloc or url.scheme:
                    continue
                count += 1
                target = (path.parent / unquote(url.path)).resolve() if url.path else path
                if (not target.is_relative_to(root) or target.relative_to(root).as_posix() not in tracked
                        or (target in docs and url.fragment and unquote(url.fragment) not in anchors[target])):
                    errors.append(f"{path.relative_to(root)}:{number}: unresolved link {link}")
    errors += required_docs(root, tracked)
    for error in sorted(errors):
        print(error)
    print(f"Checked {count} relative links in {len(docs)} documents.")
    return bool(errors)


if __name__ == "__main__":
    raise SystemExit(main())
