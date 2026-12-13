"""Remote helper for plex_lan.py, sent to python3 through a pinned SSH session."""

import hashlib
import json
import os
from pathlib import Path
import re
import secrets
import shutil
import sys
import tempfile


def command(action, *args):
    if action == "prepare":
        if not os.getuid():
            raise SystemExit("Use an unprivileged test account")
        home = Path(tempfile.mkdtemp(prefix="gs.", dir="/tmp"))
        token = secrets.token_hex()
        (home / ".trial").write_text(token)
        return [str(home), token]
    directory, token, *args = args
    home = Path(directory)
    if (
        not re.fullmatch(r"/tmp/gs\.[A-Za-z0-9_]+", directory)
        or home.is_symlink()
        or home.stat().st_uid != os.getuid()
        or home.stat().st_mode & 0o077
        or (home / ".trial").is_symlink()
        or (home / ".trial").read_text() != token
    ):
        raise SystemExit("temporary directory changed, leaving it in place")
    if action == "cleanup":
        shutil.rmtree(home)
        return
    if action == "profile":
        if home.resolve() not in Path(args[0]).resolve().parents:
            raise SystemExit("unexpected profile")
        return
    name = args[0]
    if Path(name).name != name or name in ("", ".", "..", ".trial"):
        raise SystemExit("unexpected fixture name")
    if action == "put":
        path = home / name
        with path.open("xb") as f:
            f.write(sys.stdin.buffer.read())
        path.chmod(0o700 if name in ("gosync", "seed") else 0o600)
        return hashlib.sha256(path.read_bytes()).hexdigest()

    path = home / "Downloads/GoSync" / name
    if action == "absent":
        return not os.path.lexists(path)
    if action != "remove":
        raise SystemExit("unexpected action")
    # Only unlink the known, generated test file, never the supplied path.
    reported, digest = args[1:]
    if (
        path.resolve() != home.resolve() / "Downloads/GoSync" / name
        or path.resolve() != Path(reported).resolve()
    ):
        raise SystemExit("unexpected result path")
    if path.is_symlink() or not path.is_file() or path.stat().st_nlink != 1:
        raise SystemExit("unexpected result type")
    if hashlib.sha256(path.read_bytes()).hexdigest() != digest:
        raise SystemExit("origin hash mismatch")
    path.unlink()


if __name__ == "__main__":
    print(json.dumps(command(*sys.argv[1:])))
