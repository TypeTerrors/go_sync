"""Collect the same Go notices on clean and previously used build machines."""

import json
import shutil
import subprocess
import sys
from pathlib import Path


def modules(*args):
    data = subprocess.check_output(["go", *args], text=True)
    decoder = json.JSONDecoder()
    offset = 0
    while offset < len(data):
        if data[offset].isspace():
            offset += 1
            continue
        module, offset = decoder.raw_decode(data, offset)
        yield module


def sources():
    # A go.mod checksum alone denotes metadata. Never include extra modules
    # just because a different project left their sources in GOMODCACHE.
    pinned = {
        (path, version): digest
        for path, version, digest in (
            line.split()
            for line in Path("go.sum").read_text().splitlines()
            if line.strip()
        )
        if not version.endswith("/go.mod")
    }
    selected = {}
    for module in modules("list", "-m", "-json", "all"):
        if module.get("Main"):
            continue
        dep = module.get("Replace", module)
        key = dep["Path"], dep.get("Version", "")
        if not key[1]:  # Local replacement in a developer build.
            yield module["Path"], Path(dep["Dir"])
        elif key in pinned:
            selected[key] = pinned[key]
    if selected:
        # 'go list -m' omits Dir until a module has been extracted. Ask Go
        # to materialize precisely the versions covered by the source hashes.
        args = [f"{path}@{version}" for path, version in sorted(selected)]
        for dep in modules("mod", "download", "-json", *args):
            key = dep["Path"], dep["Version"]
            if selected.pop(key) != dep["Sum"]:
                raise ValueError(f"unexpected module checksum for {dep['Path']}")
            yield dep["Path"], Path(dep["Dir"])
        if selected:
            raise ValueError(f"module source unavailable for {sorted(selected)}")


def copy_notices(destination):
    destination.mkdir(parents=True, exist_ok=True)
    goroot = Path(subprocess.check_output(["go", "env", "GOROOT"], text=True).strip())
    for name in ("LICENSE", "PATENTS"):
        shutil.copyfile(goroot / name, destination / ("Go-" + name))
    for path, root in sources():
        for notice in sorted(root.iterdir()):
            if not notice.name.upper().startswith(
                ("LICENSE", "LICENCE", "COPYING", "NOTICE", "COPYRIGHT")
            ):
                continue
            if notice.is_file() and not notice.is_symlink():
                shutil.copyfile(
                    notice, destination / (path.replace("/", "_") + "-" + notice.name)
                )


if __name__ == "__main__":
    if len(sys.argv) != 2:
        sys.exit("usage: python3 package_notices.py DESTINATION")
    copy_notices(Path(sys.argv[1]))
