#!/usr/bin/env python3
"""Print one version's section of CHANGELOG.md.

    changelog-section.py <version> [<file>]

Prints the lines after `## <version>` up to the next `## ` heading, with blank lines
trimmed from both ends. A leading `v` on the version is ignored. A missing or empty
section writes a message to stderr, prints nothing and exits 1. Standard library only.
"""
import pathlib
import sys


def section(text, version):
    version = version[1:] if version.startswith("v") else version
    out = None
    for line in text.splitlines():
        if out is None:
            if line.rstrip() == f"## {version}":
                out = []
        elif line.startswith("## "):
            break
        else:
            out.append(line)
    if out is None:
        return None
    while out and not out[0].strip():
        out.pop(0)
    while out and not out[-1].strip():
        out.pop()
    return "\n".join(out)


def main():
    if len(sys.argv) not in (2, 3):
        print(__doc__, file=sys.stderr)
        sys.exit(2)
    path = pathlib.Path(sys.argv[2] if len(sys.argv) == 3 else "CHANGELOG.md")
    body = section(path.read_text(encoding="utf-8"), sys.argv[1])
    if not body:
        print(f"no non-empty `## {sys.argv[1]}` section in {path}", file=sys.stderr)
        sys.exit(1)
    print(body)


if __name__ == "__main__":
    main()
