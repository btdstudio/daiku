#!/usr/bin/env python3
"""Check the output of `goreleaser release --snapshot --clean`.

    release-check.py <dist> [--go-mod go.mod] [--workflow .github/workflows/release.yml]
                     [--strict]

Checks the archive names and contents, sha256.sum, each binary's build info (pure Go,
the go.mod toolchain), and the version a binary prints. `file` and running a binary
need a matching host: without --strict they are skipped with a note, with --strict a
skip is a failure. The workflow check (its only trigger is a push of v* tags) is
skipped when the file is absent. Standard library only.
"""
import argparse
import hashlib
import json
import pathlib
import platform
import re
import subprocess
import sys
import tarfile
import tempfile
import zipfile

ARCHIVES = {
    "daiku-darwin-arm64.tar.gz": ("daiku", "daiku-tui"),
    "daiku-darwin-amd64.tar.gz": ("daiku", "daiku-tui"),
    "daiku-linux-amd64.tar.gz": ("daiku", "daiku-tui"),
    "daiku-windows-amd64.zip": ("daiku.exe", "daiku-tui.exe"),
}
TAG_PATTERN = "v[0-9]+.[0-9]+.[0-9]+*"
DOCS = {"README.md", "LICENSE", "CHANGELOG.md"}

failures = []


def ok(message):
    print(f"ok   {message}")


def fail(message):
    print(f"FAIL: {message}")
    failures.append(message)


def skip(message, strict):
    if strict:
        fail(f"{message} (skipped, but --strict)")
    else:
        print(f"skip {message}")


def go_version(go_mod):
    m = re.search(r"^go\s+(\S+)\s*$", pathlib.Path(go_mod).read_text(), re.M)
    if not m:
        fail(f"no go directive in {go_mod}")
        return None
    return m.group(1)


def members(archive):
    """The member names of an archive, with a flag for the binary's mode (tar only)."""
    if archive.suffix == ".zip":
        with zipfile.ZipFile(archive) as z:
            return {i.filename for i in z.infolist()}, None
    with tarfile.open(archive, "r:gz") as t:
        infos = t.getmembers()
    return {i.name for i in infos}, {i.name: i.mode for i in infos}


def extract(archive, dest, name):
    """Extract one member and return its path."""
    if archive.suffix == ".zip":
        with zipfile.ZipFile(archive) as z:
            z.extract(name, dest)
    else:
        with tarfile.open(archive, "r:gz") as t:
            if hasattr(tarfile, "data_filter"):
                t.extract(name, dest, filter="data")
            else:
                t.extract(name, dest)
    return pathlib.Path(dest) / name


def check_names(dist):
    for name in [*ARCHIVES, "sha256.sum"]:
        if (dist / name).is_file():
            ok(f"{name} exists")
        else:
            fail(f"{name} is missing from {dist}")


def check_contents(dist):
    for name, binaries in ARCHIVES.items():
        archive = dist / name
        if not archive.is_file():
            continue
        names, modes = members(archive)
        want = {*binaries, *DOCS}
        if names != want:
            fail(f"{name} holds {sorted(names)}, want {sorted(want)}")
        else:
            ok(f"{name} holds exactly {sorted(want)}")
        for binary in binaries:
            if modes is not None and binary in modes and modes[binary] & 0o777 != 0o755:
                fail(f"{name}: {binary} has mode {oct(modes[binary] & 0o777)}, want 0755")


def check_sums(dist):
    sums = dist / "sha256.sum"
    if not sums.is_file():
        return
    lines = sums.read_text().splitlines()
    for name in ARCHIVES:
        archive = dist / name
        if not archive.is_file():
            continue
        want = hashlib.sha256(archive.read_bytes()).hexdigest()
        matches = [ln for ln in lines if ln.endswith(f"  {name}")]
        if len(matches) != 1:
            fail(f"sha256.sum has {len(matches)} lines for {name}, want 1")
        elif matches[0] != f"{want}  {name}":
            fail(f"sha256.sum line for {name} is {matches[0]!r}, want {want}  {name}")
        else:
            ok(f"sha256.sum line for {name}")


def check_build_info(dist, goversion):
    if goversion is None:
        return
    with tempfile.TemporaryDirectory() as tmp:
        for name, binaries in ARCHIVES.items():
            archive = dist / name
            if not archive.is_file():
                continue
            dest = pathlib.Path(tmp) / name
            for binary in binaries:
                label = f"{name} {binary}"
                try:
                    path = extract(archive, dest, binary)
                except KeyError:
                    fail(f"{label}: not in the archive")
                    continue
                r = subprocess.run(
                    ["go", "version", "-m", str(path)], capture_output=True, text=True
                )
                if r.returncode != 0:
                    fail(f"go version -m {label}: {r.stderr.strip()}")
                    continue
                first = r.stdout.splitlines()[0] if r.stdout else ""
                if not first.endswith(f": go{goversion}"):
                    fail(f"{label}: toolchain line is {first!r}, want go{goversion}")
                elif "\tbuild\tCGO_ENABLED=0" not in r.stdout:
                    fail(f"{label}: build info lacks CGO_ENABLED=0")
                else:
                    ok(f"{label}: go{goversion}, CGO_ENABLED=0")


def host_archive():
    system = platform.system()
    machine = platform.machine().lower()
    arch = "arm64" if machine in ("arm64", "aarch64") else "amd64"
    os_name = {"Darwin": "darwin", "Linux": "linux"}.get(system)
    return f"daiku-{os_name}-{arch}.tar.gz" if os_name else None


def check_binary(dist, strict):
    meta = dist / "metadata.json"
    try:
        version = json.loads(meta.read_text())["version"]
    except (OSError, ValueError, KeyError):
        fail(f"{meta} has no version")
        return
    want = f"daiku v{version}"
    with tempfile.TemporaryDirectory() as tmp:
        linux = dist / "daiku-linux-amd64.tar.gz"
        if linux.is_file():
            if platform.system() == "Linux" and platform.machine().lower() in ("x86_64", "amd64"):
                path = extract(linux, pathlib.Path(tmp) / "linux", "daiku")
                r = subprocess.run(["file", "-L", str(path)], capture_output=True, text=True)
                if "statically linked" in r.stdout:
                    ok("file: linux binary is statically linked")
                else:
                    fail(f"file says {r.stdout.strip()!r}, want statically linked")
            else:
                skip("file on the linux binary (host is not linux/amd64)", strict)
        # Run the host's own binary (the linux one on a linux/amd64 host).
        name = host_archive()
        if name and (dist / name).is_file():
            runnable = name != "daiku-linux-amd64.tar.gz" or platform.system() == "Linux"
        else:
            runnable = False
        if not runnable:
            skip("running a binary (no archive for this host)", strict)
            return
        if name != "daiku-linux-amd64.tar.gz":
            print(f"note running {name} (the linux binary can't run on this host)")
        path = extract(dist / name, pathlib.Path(tmp) / "run", "daiku")
        r = subprocess.run([str(path), "version"], capture_output=True, text=True)
        got = r.stdout.strip()
        if r.returncode == 0 and got == want:
            ok(f"{name}: daiku version prints {got!r}")
        else:
            fail(f"{name}: daiku version printed {got!r}, want {want!r}")
        try:
            tui = extract(dist / name, pathlib.Path(tmp) / "run", "daiku-tui")
        except KeyError:
            fail(f"{name}: daiku-tui is not in the archive")
            return
        r = subprocess.run([str(tui), "--version"], capture_output=True, text=True)
        got = r.stdout.strip()
        if r.returncode == 0 and got == f"v{version}":
            ok(f"{name}: daiku-tui --version prints {got!r}")
        else:
            fail(f"{name}: daiku-tui --version printed {got!r}, want 'v{version}'")


def check_workflow(path):
    p = pathlib.Path(path)
    if not p.is_file():
        print(f"skip {path} is absent")
        return
    lines = p.read_text().splitlines()
    try:
        i = next(n for n, ln in enumerate(lines) if re.match(r"^on\s*:\s*$", ln))
    except StopIteration:
        fail(f"{path} has no on: block")
        return
    keys = []
    push_keys = []
    in_push = False
    for ln in lines[i + 1 :]:
        if not ln.strip() or ln.lstrip().startswith("#"):
            continue
        if not ln.startswith(" "):
            break
        indent = len(ln) - len(ln.lstrip())
        if indent == 2:
            keys.append(ln.strip().split(":")[0])
            in_push = keys[-1] == "push"
        elif indent == 4 and in_push:
            push_keys.append(ln.strip().split(":")[0])
    if keys != ["push"]:
        fail(f"{path} triggers on {keys}, want only push")
    elif push_keys != ["tags"]:
        fail(f"{path} push has keys {push_keys}, want only tags")
    elif f"      - '{TAG_PATTERN}'" not in lines or sum(TAG_PATTERN in ln for ln in lines) != 1:
        fail(f"{path} lacks the one tag pattern {TAG_PATTERN}")
    else:
        ok(f"{path} triggers only on a push of {TAG_PATTERN}")


def main():
    ap = argparse.ArgumentParser(description=__doc__.split("\n")[0])
    ap.add_argument("dist")
    ap.add_argument("--go-mod", default="go.mod")
    ap.add_argument("--workflow")
    ap.add_argument("--strict", action="store_true")
    args = ap.parse_args()
    dist = pathlib.Path(args.dist)
    check_names(dist)
    check_contents(dist)
    check_sums(dist)
    check_build_info(dist, go_version(args.go_mod))
    check_binary(dist, args.strict)
    if args.workflow:
        check_workflow(args.workflow)
    if failures:
        print(f"{len(failures)} check(s) failed")
        sys.exit(1)
    print("all checks passed")


if __name__ == "__main__":
    main()
