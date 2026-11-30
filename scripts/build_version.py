#!/usr/bin/env python3
"""Validate release identity and produce shell-safe Go linker arguments."""
import argparse
import json
import os
from pathlib import Path
import re
import shlex
import subprocess
import sys

ROOT = Path(__file__).resolve().parents[1]
PACKAGE = "github.com/TypeTerrors/go_sync/internal/version"


def git(root, *args):
    return subprocess.check_output(["git", "-C", str(root), *args], text=True,
                                   stderr=subprocess.PIPE).strip()


def metadata(root=ROOT, environ=None):
    env = os.environ if environ is None else environ
    tag = env.get("GOSYNC_RELEASE_TAG", "")
    requested = env.get("GOSYNC_RELEASE_COMMIT", "")
    commit = git(root, "rev-parse", "HEAD")
    dirty = bool(git(root, "status", "--porcelain=v1", "--untracked-files=all", "--ignore-submodules=none"))
    if tag or requested:
        match = re.fullmatch(r"v_([0-9a-f]{6})\.([0-9a-f]{1,12})", tag)
        if not match or not re.fullmatch(r"[0-9a-f]{40}", requested):
            raise ValueError("set both GOSYNC_RELEASE_TAG=v_<six SHA chars>.<hex Unix timestamp> and GOSYNC_RELEASE_COMMIT=<full SHA>")
        if match[1] != requested[:6] or requested != commit:
            raise ValueError("release tag/SHA does not match the checked-out commit")
        if dirty:
            raise ValueError("release stamping requires clean tracked and untracked source; commit or remove local changes first")
        try:
            target = git(root, "rev-parse", "--verify", f"refs/tags/{tag}^{{commit}}")
        except subprocess.CalledProcessError as error:
            raise ValueError("release tag is missing locally; fetch the exact tag before building") from error
        if target != commit:
            raise ValueError("release tag points to a different commit")
    return {"tag": tag or "dev", "commit": commit, "dirty": dirty,
            "release": bool(tag), "epoch": int(git(root, "show", "-s", "--format=%ct", "HEAD")),
            "count": int(git(root, "rev-list", "--count", "HEAD"))}


def ldflags(info):
    # Release inputs are restricted to lowercase hexadecimal/digits/punctuation;
    # this string is one quoted shell argument, never evaluated as shell code.
    if not info["release"]:
        return ""
    return f'-X={PACKAGE}.Tag={info["tag"]} -X={PACKAGE}.Commit={info["commit"]}'


def verify_binary(binary, info, system, arch, product="GoSync"):
    """Check source/target metadata and run --version only for native targets."""
    output = subprocess.check_output(["go", "version", "-m", str(binary)], text=True)
    settings = {}
    for line in output.splitlines():
        if line.startswith("\tbuild\t"):
            key, value = line[len("\tbuild\t"):].split("=", 1)
            # go version quotes build values containing spaces or shell syntax.
            parsed = shlex.split(value)
            settings[key] = parsed[0] if parsed else ""
    expected = {"GOOS": system, "GOARCH": arch}
    # Some Go versions omit VCS settings for linked Git worktrees even with
    # -buildvcs=true. Git above remains the release source authority; compare
    # Go's independent metadata whenever it is available.
    if "vcs.revision" in settings:
        expected["vcs.revision"] = info["commit"]
    if "vcs.modified" in settings:
        expected["vcs.modified"] = str(info["dirty"]).lower()
    for key, value in expected.items():
        actual = settings.get(key, "")
        if actual != value:
            raise ValueError(f"{binary}: build identity mismatch for {key}; rebuild both binaries from this source")
    host = subprocess.check_output(["go", "env", "GOHOSTOS", "GOHOSTARCH"], text=True).splitlines()
    if host == [system, arch]:
        revision = info["commit"] if info["release"] else settings.get("vcs.revision", "unknown")
        label = info["tag"] if info["release"] else "dev" + ("-" + revision[:6] if revision != "unknown" else "") + ("-dirty" if settings.get("vcs.modified") == "true" else "")
        expected_version = f'{product} {label} (commit {revision})'
        actual = subprocess.check_output([str(Path(binary).resolve()), "--version"], text=True, timeout=15).strip()
        if actual != expected_version:
            raise ValueError(f"{binary}: embedded version mismatch; expected {expected_version!r}, received {actual!r}")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--ldflags", action="store_true")
    parser.add_argument("--verify", type=Path)
    parser.add_argument("--os")
    parser.add_argument("--arch")
    parser.add_argument("--product", default="GoSync")
    args = parser.parse_args()
    info = metadata()
    if args.verify:
        if not args.os or not args.arch:
            parser.error("--verify requires --os and --arch")
        verify_binary(args.verify, info, args.os, args.arch, args.product)
    elif args.ldflags:
        print(ldflags(info))
    else:
        print(json.dumps(info, sort_keys=True))


if __name__ == "__main__":
    try:
        main()
    except (ValueError, subprocess.CalledProcessError) as error:
        print(f"GoSync build identity: {error}", file=sys.stderr)
        sys.exit(1)
