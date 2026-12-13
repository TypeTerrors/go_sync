#!/usr/bin/env python3
"""Upgrade two trusted native GoSync packages in a disposable dpkg database."""

import argparse
import io
import json
import os
import re
import subprocess
import tarfile
import tempfile
from pathlib import Path


def run(*args):
    result = subprocess.run(args, text=True, capture_output=True, check=False, timeout=90)
    if result.returncode:
        raise SystemExit(result.stderr.strip() or f"{args[0]} failed with code {result.returncode}")
    return result.stdout.strip()


def inspect_package(path, arch):
    # Only accept the project's script-free packages. No maintainer scripts.
    data = subprocess.check_output(["dpkg-deb", "--ctrl-tarfile", path], timeout=15)
    with tarfile.open(fileobj=io.BytesIO(data)) as control:
        entries = [f for f in control if not f.isdir()]
        if len(entries) != 1 or not entries[0].isfile() or entries[0].name.removeprefix("./") != "control":
            raise SystemExit(f"Expected only a control file in {path.name}.")
    if run("dpkg-deb", "-f", path, "Package") != "gosync-desktop":
        raise SystemExit(f"Expected a gosync-desktop package in {path.name}.")
    if run("dpkg-deb", "-f", path, "Architecture") != arch:
        raise SystemExit(f"Use a native {arch} build instead of {path.name}.")
    commit = run("dpkg-deb", "-f", path, "X-GoSync-Revision")
    if not re.fullmatch("[0-9a-f]{40}", commit):
        raise SystemExit(f"Missing or invalid revision in {path.name}.")
    return run("dpkg-deb", "-f", path, "Version"), commit


def upgrade(base, packages):
    arch = run("dpkg", "--print-architecture")
    versions = [inspect_package(p, arch) for p in packages]
    if subprocess.run(
        ["dpkg", "--compare-versions", versions[0][0], "lt", versions[1][0]], check=False, timeout=10
    ).returncode:
        raise SystemExit("The candidate package must have a higher version.")
    root = base / "root"
    db = root / "var/lib/dpkg"
    db.mkdir(parents=True)
    (db / "status").touch()
    cli = root / "usr/bin/gosync"
    docs = root / "usr/share/doc/gosync-desktop"
    invite = base / "invitation"
    config = base / "workspace.json"
    previous_workspace = None
    print("Using a temporary dpkg root. No dependency resolution, triggers or service startup.")
    for i, (pkg, (version, revision)) in enumerate(zip(packages, versions, strict=True)):
        # The temporary database deliberately has no OS packages. Running
        # both binaries below tests the host's actual shared libraries.
        run(
            "dpkg",
            f"--root={root}",
            f"--admindir={db}",
            "--force-not-root",
            "--force-depends",
            "--no-triggers",
            "--install",
            pkg,
        )
        state = run(
            "dpkg-query",
            f"--admindir={db}",
            "-W",
            "-f=${Status} ${Version}",
            "gosync-desktop",
        )
        assert state == "install ok installed " + version, state
        for name in ("gosync", "gosync-desktop"):
            binary = root / "usr/bin" / name
            assert binary.resolve(strict=True) == root / "usr/lib/gosync" / name
            assert revision in run(binary, "--version")
        assert json.loads((docs / "build-info.json").read_text())["commit"] == revision
        if i == 0 and not (docs / "Walkthroughs.html").exists():
            # A pre-download release shipped Markdown and private workspaces.
            # Never accept missing HTML for a modern package or the candidate.
            help_text = subprocess.check_output([cli, "--help"], stderr=subprocess.STDOUT, text=True, timeout=15)
            commands = next(line for line in help_text.splitlines() if line.startswith("Commands:"))
            assert "init" in commands and "downloads" not in commands
            assert (docs / "INSTALLING.md").stat().st_size
            (base / "shared").mkdir()
            run(cli, "trust", "init", "--out", base / "ca")
            run(cli, "trust", "issue", "--authority", base / "ca", "--name", "Lab", "--out", base / "identity")
            run(cli, "init", "--config", config, "--sync-folder", base / "shared",
                "--identity", base / "identity", "--receive-mode", "off")
            previous_workspace = json.loads(run(cli, "config", "--config", config))
            assert previous_workspace["insecure"] is False and previous_workspace["receive_mode"] == "off"
        else:
            assert (docs / "Walkthroughs.html").stat().st_size
            if i == 0:
                run(cli, "downloads", "invite", "--profile", base / "one", "--name", "Lab", "--out", invite)
            elif previous_workspace is not None:
                assert json.loads(run(cli, "config", "--config", config)) == previous_workspace
            else:
                run(cli, "downloads", "join", "--profile", base / "two", "--identity", invite)
        print(f"PASS · {arch} {state}, CLI and tray identify {revision[:12]}")
    if previous_workspace is not None:
        print("PASS · the updated CLI read the earlier private workspace with unchanged settings")
    else:
        print("PASS · the updated CLI accepted the earlier private invitation without starting a service")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("previous", type=Path)
    parser.add_argument("candidate", type=Path)
    args = parser.parse_args()
    if not __debug__ or not os.getuid() or not os.geteuid():
        parser.error("use an unprivileged account with Python assertions enabled")
    packages = [p.resolve(strict=True) for p in (args.previous, args.candidate)]
    os.environ.clear()
    os.umask(0o077)
    with tempfile.TemporaryDirectory(prefix="gs-upgrade-", dir="/tmp") as tmp:
        os.environ.update(HOME=tmp, PATH="/usr/sbin:/usr/bin:/sbin:/bin", LANG="C.UTF-8")
        os.chdir(tmp)
        upgrade(Path(tmp), packages)
