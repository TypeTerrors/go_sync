"""Remote half of the disposable project trial. Sent over the same SSH session as lan_peer.py."""

import hashlib
import json
import os
import subprocess
import sys
import tempfile
from pathlib import Path

request = json.load(sys.stdin)
op = request["op"]
root = Path(request["root"])
files = root / "files"
state = root / "state"
config = root / "peer.json"
binary = root / "gosync"
env = {
    **os.environ,
    "PATH": os.environ["PATH"] + os.pathsep + str(Path.home() / "bin"),
    "GOTOOLCHAIN": "local",
    "GOPROXY": "off",
    "GOENV": "off",
    "GOWORK": "off",
    "CGO_ENABLED": "0",
    "GOCACHE": str(root / "build-cache"),
}
os.umask(0o077)


def run(*args, cwd=root, fail=False):
    p = subprocess.run(args, check=False, capture_output=True, text=True, timeout=70, cwd=cwd, env=env)
    if fail:
        if p.returncode == 0:
            raise AssertionError(f"{args[1]} should have failed")
        return p.stderr.strip()
    if p.returncode:
        sys.exit(p.stderr[-1500:] or p.stdout[-1500:] or f"{args[0]} returned {p.returncode}")
    return p.stdout.strip()


def target(name):
    if not name or name == "." or Path(name).is_absolute() or ".." in Path(name).parts:
        raise ValueError("test paths must stay below the isolated root")
    return files / name


def build():
    # Never execute arbitrary files from a replica. Build only exact copies
    # of our small, known test fixtures in a fresh directory outside sync.
    with tempfile.TemporaryDirectory(dir=root) as d:
        work = Path(d)
        for name, text in request["sources"].items():
            src = target(name)
            data = src.read_bytes()
            if src.is_symlink() or data != text.encode():
                raise AssertionError("unexpected source " + name)
            out = work / name
            out.parent.mkdir(parents=True, exist_ok=True)
            out.write_bytes(data)
        run("go", "test", "-count=1", "./...", cwd=work)
        run(
            "tsc",
            "--strict",
            "--target",
            "ES2020",
            "--module",
            "commonjs",
            "--outDir",
            "out",
            "site/bill.ts",
            "site/test.ts",
            cwd=work,
        )
        run("node", "out/test.js", cwd=work)
    return True


result = None
if op == "tools":
    binary.chmod(0o700)
    with tempfile.TemporaryDirectory(dir=root) as d:
        marker = Path(d) / "CASE"
        marker.touch()
        result = {
            "cli": run(binary, "--version"),
            "go": run("go", "version"),
            "ts": run("tsc", "-v"),
            "node": run("node", "-v"),
            "case_sensitive": not (Path(d) / "case").exists(),
        }
elif op == "publish":
    for name, text in request["files"].items():
        p = target(name)
        p.parent.mkdir(parents=True, exist_ok=True)
        previous = p.stat() if request.get("same_time") else None
        with tempfile.NamedTemporaryFile(dir=p.parent, prefix=".editor-", delete=False) as f:
            f.write(text.encode())
            os.fchmod(f.fileno(), 0o755 if name == "tools/check" else 0o644)
            f.flush()
            if previous:
                assert f.tell() == previous.st_size and p.read_bytes() != text.encode()
                os.utime(f.fileno(), ns=(previous.st_atime_ns, previous.st_mtime_ns))
            os.fsync(f.fileno())
        os.replace(f.name, p)
        if previous:
            assert p.stat().st_mtime_ns == previous.st_mtime_ns and p.stat().st_ino != previous.st_ino
elif op == "initialize":
    run(
        binary,
        "init",
        "--config",
        config,
        "--sync-folder",
        files,
        "--state-dir",
        state,
        "--identity",
        root / "identity",
        "--folder-id",
        request["group"],
        "--bootstrap",
        request["bootstrap"],
        "--receive-mode",
        "off",
        "--receive-folder",
        root / "incoming",
    )
    cfg = json.loads(config.read_text())
    cfg.update({"port": str(request["port"]), "sync-interval": "250ms", "no-dht": True})
    if request["other"]:
        cfg.update({"peers": request["other"], "no-mdns": True})
    config.write_text(json.dumps(cfg))
    run(binary, "config", "--config", config)
elif op == "build":
    result = build()
elif op == "refresh":
    result = run(binary, "rescan", "--state-dir", state)
elif op == "blocked_refresh":
    result = run(binary, "rescan", "--state-dir", state, "--wait", "1s", fail=True)
elif op == "conflict":
    result = {}
    for meta in (files / ".gosync-conflicts").glob("*/details.json"):
        data = meta.parent / "data"
        if json.loads(meta.read_text()).get("path") == request["name"] and data.is_file():
            result[meta.parent.name] = hashlib.sha256(data.read_bytes()).hexdigest()
elif op in ("verify", "history", "restore"):
    text = run(binary, op, "--sync-folder", files, "--state-dir", state, *request.get("args", []))
    result = json.loads(text) if text else None
elif op == "archive":
    if (root / "identity.key").exists():
        raise RuntimeError("private recovery key must never reach a source")
    result = run(
        binary,
        "backup",
        "--sync-folder",
        files,
        "--state-dir",
        state,
        "--age-recipients",
        "recipient.txt",
        "--out",
        "copy.tar.age",
        fail=request["busy"],
    )
    if request["busy"] and (root / "copy.tar.age").exists():
        raise RuntimeError("published a live backup")
elif op == "recover":
    # The controller supplies a disposable recovery identity only to a
    # clean offline host. Remove that temporary copy before starting sync.
    key = root / "identity.key"
    try:
        if config.exists() or any(state.iterdir()):
            raise RuntimeError("recovery needs a new profile")
        files.rmdir()  # Only the empty directory from prepare can be removed.
        args = ["--archive", "copy.tar.age", "--sha256", request["digest"]]
        run(binary, "backup", "check", *args, "--captured-at", request["point"], "--max-age", "75m")
        run(binary, "recover", *args, "--age-identity", key, "--out", files)
    finally:
        key.unlink(missing_ok=True)
    result = not key.exists()
else:
    raise ValueError("unknown project operation")
print(json.dumps(result))
