#!/usr/bin/env python3
"""Isolated three-peer mDNS regression suite; requires Go, Docker and Compose."""
import hashlib
import json
import os
from pathlib import Path
import subprocess
import tempfile
import threading
import time

repo = Path(__file__).resolve().parents[1]
root = Path(tempfile.mkdtemp(prefix="gosync-regression-"))
env = dict(os.environ, TEST_ROOT=str(root), TEST_UID=str(os.getuid()), TEST_GID=str(os.getgid()))
command = ["docker", "compose", "-p", root.name.replace("_", "0"), "-f", str(repo / "compose.test.yaml")]
results = []
peers = [root / n / "files" for n in "abc"]
for n in "abc":
    for kind in ("files", "state"):
        (root / n / kind).mkdir(parents=True)

def compose(*args):
    return subprocess.run(command + list(args), cwd=repo, env=env, check=True, capture_output=True, text=True).stdout

def wait(predicate, timeout=15):
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        try:
            if predicate():
                return True
        except (FileNotFoundError, OSError):
            pass
        time.sleep(.1)
    return False

def equals(name, data, selected=None):
    return all((p / name).read_bytes() == data for p in (selected or peers))

def check(name, predicate):
    passed = wait(predicate)
    results.append({"test": name, "passed": passed})
    print(f'{"PASS" if passed else "FAIL"} {name}', flush=True)
    if not passed:
        raise AssertionError(name)

try:
    (repo / ".test-bin").mkdir(exist_ok=True)
    subprocess.run(["go", "build", "-o", str(repo / ".test-bin/gosync"), "./cmd/server"], cwd=repo, env=dict(os.environ, CGO_ENABLED="0"), check=True)
    compose("up", "-d", "--build")
    check("mDNS discovery with different ports", lambda: compose("logs").count("Discovered peer") >= 3)
    content = b"abcdefghij"
    (peers[0] / "text").write_bytes(content)
    check("create", lambda: equals("text", content))
    content = b"abc"
    (peers[1] / "text").write_bytes(content)
    check("shrink from peer B", lambda: equals("text", content))
    time.sleep(1)
    check("no stale contents echoed back", lambda: equals("text", content))
    for content in (b"z" * 200000, b"short", b""):
        (peers[2] / "text").write_bytes(content)
        check(f"resize to {len(content)} bytes from C", lambda: equals("text", content))
    binary = bytes(range(256)) * 1024 + b"tail"
    (peers[0] / "binary").write_bytes(binary)
    check("binary including partial last chunk", lambda: equals("binary", binary))
    (peers[0] / "binary").chmod(0o755)
    check("executable permissions", lambda: all((p / "binary").stat().st_mode & 0o777 == 0o755 for p in peers))
    (peers[0] / "empty").touch()
    check("empty file", lambda: equals("empty", b""))
    (peers[0] / ".env").write_bytes(b"KEY=value")
    check("dotfile", lambda: equals(".env", b"KEY=value"))
    (peers[0] / "src/nested").mkdir(parents=True)
    (peers[0] / "src/nested/index.ts").write_bytes(b"export {}")
    check("new nested directories and file", lambda: equals("src/nested/index.ts", b"export {}"))
    (peers[1] / "src").rename(peers[1] / "renamed")
    check("directory rename removes old tree", lambda: equals("renamed/nested/index.ts", b"export {}") and all(not (p / "src").exists() for p in peers))
    (peers[0] / "binary").rename(peers[0] / "moved")
    check("file rename removes old name", lambda: equals("moved", binary) and all(not (p / "binary").exists() for p in peers))
    # Editor save by temporary-file replacement.
    (peers[0] / "save.tmp").write_bytes(b"new contents")
    (peers[0] / "save.tmp").replace(peers[0] / "text")
    check("atomic editor save", lambda: equals("text", b"new contents"))
    compose("stop", "b")
    (peers[0] / "moved").unlink()
    (peers[2] / "text").write_bytes(b"changed offline")
    check("remaining peers survive disconnect", lambda: equals("text", b"changed offline", [peers[0], peers[2]]))
    check("delete while peer offline", lambda: not (peers[0] / "moved").exists() and not (peers[2] / "moved").exists())
    compose("restart", "a")
    compose("start", "b")
    check("restart recovers existing-file updates", lambda: equals("text", b"changed offline"))
    check("persistent tombstones prevent resurrection", lambda: all(not (p / "moved").exists() for p in peers))
    time.sleep(2)
    check("deletion stays deleted", lambda: all(not (p / "moved").exists() for p in peers))
    # Keep writing faster than the old 500 ms debounce. Observe actual replicas
    # while the writer is still active, not only after it closes the file.
    finished = threading.Event()
    writer_errors = []
    def download():
        try:
            with (peers[0] / "download.bin").open("wb") as out:
                for i in range(100):
                    out.write(bytes([i]) * 16384)
                    out.flush()
                    time.sleep(.04)
        except Exception as error:
            writer_errors.append(str(error))
        finally:
            finished.set()
    writer = threading.Thread(target=download)
    writer.start()
    try:
        check("replicas receive bytes while download is still writing",
              lambda: not finished.is_set() and all((p / "download.bin").stat().st_size > 0 for p in peers[1:]))
        observed = [(p / "download.bin").stat().st_size for p in peers[1:]]
        check("replicas keep growing before writer finishes",
              lambda: not finished.is_set() and all((p / "download.bin").stat().st_size > n for p, n in zip(peers[1:], observed)))
    finally:
        writer.join()
    if writer_errors:
        raise AssertionError(writer_errors)
    expected_download = b"".join(bytes([i]) * 16384 for i in range(100))
    check("completed download has exact bytes on every peer", lambda: equals("download.bin", expected_download))
    check("growth reuses existing bytes", lambda: any("Delta download.bin:" in line and "reused_bytes=0" not in line for line in compose("logs").splitlines()))
    # Replace a block in a preallocated binary file without changing its length.
    with (peers[1] / "download.bin").open("r+b") as out:
        out.seek(70000)
        out.write(b"PATCH")
    expected_download = expected_download[:70000] + b"PATCH" + expected_download[70005:]
    check("same-size binary patch propagates from B", lambda: equals("download.bin", expected_download))
    # Serialize a few snapshots so a newer scan cannot hide append capability
    # behind the valid stale-snapshot fallback. All bytes are non-repeating.
    append_name = "append-snapshots.bin"
    append_data = hashlib.shake_256(b"gosync-append-integration-base-v1").digest(2 * 1024 * 1024 + 13)
    def publish_append(data):
        # Build replacements outside the watched folder on the same filesystem;
        # the prefix edit and growth must arrive as one source revision.
        temporary = root / "a" / "append-input"
        temporary.write_bytes(data)
        temporary.replace(peers[0] / append_name)
    publish_append(append_data)
    check("append basis reaches every peer", lambda: equals(append_name, append_data))
    append_sizes = []
    for index, length in enumerate((17, 65536 + 19, 131072 + 7)):
        tail = hashlib.shake_256(f"gosync-append-tail-{index}".encode()).digest(length)
        with (peers[0] / append_name).open("ab") as out:
            out.write(tail)
        append_data += tail
        append_sizes.append(len(append_data))
        check(f"same-origin append snapshot {index + 1} has exact bytes", lambda: equals(append_name, append_data))
    def committed_appends(sizes):
        logs = compose("logs", "--no-color")
        return all(f"Append {append_name}: committed verified snapshot bytes={size} " in logs for size in sizes)
    check("serialized growth commits through the append fast path", lambda: committed_appends(append_sizes))
    previous_append = append_data
    append_data = append_data[:31] + bytes([append_data[31] ^ 0xff]) + append_data[32:] + b"new suffix after an earlier-byte rewrite\x00\xff"
    publish_append(append_data)
    check("same-origin prefix rewrite plus growth converges exactly", lambda: equals(append_name, append_data))
    check("changed prefix triggers verified delta fallback", lambda: f"Append {append_name}: candidate hash differs; falling back to delta" in compose("logs", "--no-color"))
    previous_version = hashlib.sha256(append_name.encode()).hexdigest() + "-" + hashlib.sha256(previous_append).hexdigest()
    check("prefix rewrite preserves receiver history", lambda: all((root / peer / "state/versions" / previous_version).read_bytes() == previous_append for peer in "bc"))
    tail = b"append again after verified fallback\x00"
    with (peers[0] / append_name).open("ab") as out:
        out.write(tail)
    append_data += tail
    check("append after prefix-rewrite recovery converges", lambda: equals(append_name, append_data))
    check("append fast path resumes after a prefix rewrite", lambda: committed_appends([len(append_data)]))
    # A reproducible, non-repeating basis makes offset shifts meaningful: a
    # repeated-byte fixture could appear reusable even with the old matcher.
    shifted = hashlib.shake_256(b"gosync-shifted-block-integration-v1").digest(2 * 1024 * 1024 + 137)
    def publish_shifted(peer, data):
        temporary = peer / ".gosync-local-shift-input"
        temporary.write_bytes(data)
        temporary.replace(peer / "shifted.bin")
    publish_shifted(peers[0], shifted)
    check("non-repeating delta basis reaches every peer", lambda: equals("shifted.bin", shifted))
    shifted = b"inserted before the original first byte\n" + shifted
    publish_shifted(peers[1], shifted)
    check("prefix insertion preserves shifted binary contents", lambda: equals("shifted.bin", shifted))
    middle = len(shifted) // 2 + 17
    shifted = shifted[:middle] + b"unaligned middle insertion\x00\xff" + shifted[middle:]
    publish_shifted(peers[2], shifted)
    check("middle insertion converges from another origin", lambda: equals("shifted.bin", shifted))
    shifted = shifted[:70001] + shifted[70001 + 12345:]
    publish_shifted(peers[0], shifted)
    check("unaligned deletion preserves exact shorter binary contents", lambda: equals("shifted.bin", shifted))
    # Rotate at unaligned boundaries so matching must find old bytes at new
    # offsets, including reads beyond the replacement's current output position.
    cut = 5 * 65536 + 113
    shifted = shifted[cut:] + shifted[:cut]
    publish_shifted(peers[1], shifted)
    check("moved binary ranges preserve exact content on all peers", lambda: equals("shifted.bin", shifted))
    subprocess.run([str(repo / ".test-bin/gosync"), "complete", "--file", str(peers[1] / "download.bin")], check=True, capture_output=True)
    check("explicit completion marker validates on all peers", lambda: all(subprocess.run([str(repo / ".test-bin/gosync"), "verify-complete", "--file", str(p / "download.bin")], capture_output=True).returncode == 0 for p in peers))
    (peers[0] / "conflict-demo.txt").write_bytes(b"common base")
    check("common base before offline conflict", lambda: equals("conflict-demo.txt", b"common base"))
    compose("stop")
    conflicting = [b"offline edit A", b"offline edit B", b"offline edit C"]
    for peer, data in zip(peers, conflicting):
        (peer / "conflict-demo.txt").write_bytes(data)
    compose("start")
    check("offline concurrent edits converge at main path", lambda: len({(p / "conflict-demo.txt").read_bytes() for p in peers}) == 1)
    def preserved_everywhere():
        for p in peers:
            contents = {(p / "conflict-demo.txt").read_bytes()}
            contents.update(f.read_bytes() for f in (p / ".gosync-conflicts").glob("*/data"))
            if not set(conflicting).issubset(contents):
                return False
        return True
    check("every concurrent version preserved on all peers", preserved_everywhere)
    (peers[1] / "conflict-demo.txt").write_bytes(b"resolved after seeing conflicts")
    check("subsequent resolution propagates", lambda: equals("conflict-demo.txt", b"resolved after seeing conflicts"))
    (peers[0] / "retention-demo").write_bytes(b"stale offline copy")
    check("retention test base replicated", lambda: equals("retention-demo", b"stale offline copy"))
    compose("stop", "b")
    (peers[0] / "retention-demo").unlink()
    check("retention deletion reaches online peer", lambda: not (peers[2] / "retention-demo").exists())
    compose("stop", "a", "c")
    pruned = subprocess.run([str(repo / ".test-bin/gosync"), "prune", "--sync-folder", str(peers[0]), "--state-dir", str(root / "a/state"), "--older-than", "1ns"], check=True, capture_output=True, text=True)
    check("deletion history compacted through CLI", lambda: json.loads(pruned.stdout)["tombstones_compacted"] > 0)
    compose("start", "a", "b")
    check("offline copy cannot resurrect compacted deletion", lambda: all(not (p / "retention-demo").exists() for p in peers[:2]))
    compose("start", "c")
    policy = b"node_modules/\ndist/\n*.tmp\n"
    (peers[0] / ".gosyncignore").write_bytes(policy)
    check("shared project exclusions", lambda: equals(".gosyncignore", policy))
    for i in range(120):
        target = peers[0] / f"project/package{i // 20}/module{i}.ts"
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_bytes(f"export const value = {i};\n".encode())
    (peers[0] / "node_modules").mkdir()
    (peers[0] / "node_modules/local.js").write_bytes(b"local dependency")
    (peers[0] / "dist").mkdir()
    (peers[0] / "dist/bundle.js").write_bytes(b"generated locally")
    check("many-file project propagates", lambda: all(equals(f"project/package{i // 20}/module{i}.ts", f"export const value = {i};\n".encode()) for i in range(120)))
    check("dependency and build output stay local", lambda: all(not (p / "node_modules").exists() and not (p / "dist").exists() for p in peers[1:]))
    for i in range(20):
        target = peers[1] / f"project/package0/module{i}.ts"
        temporary = target.with_suffix(".tmp")
        temporary.write_bytes(f"// edited module {i}\n".encode())
        temporary.replace(target)
    check("project editor save burst", lambda: all(equals(f"project/package0/module{i}.ts", f"// edited module {i}\n".encode()) for i in range(20)))
    stamp_ns = 1700000000123000000
    os.utime(peers[2] / "project/package0/module0.ts", ns=(stamp_ns, stamp_ns))
    check("regular file timestamp propagates", lambda: all((p / "project/package0/module0.ts").stat().st_mtime_ns == stamp_ns for p in peers))
    (peers[2] / "project").rename(peers[2] / "moved-project")
    check("project directory move converges", lambda: all(not (p / "project").exists() for p in peers) and all(equals(f"moved-project/package0/module{i}.ts", f"// edited module {i}\n".encode()) for i in range(20)))
    for directory, filename in (("node_modules", "local.js"), ("dist", "bundle.js")):
        (peers[0] / directory / filename).unlink()
        (peers[0] / directory).rmdir()
    # Compare every path, byte hash and executable bit, not just selected files.
    def manifest(p):
        return {str(x.relative_to(p)): ("dir" if x.is_dir() else hashlib.sha256(x.read_bytes()).hexdigest(), 0 if x.is_dir() else x.stat().st_mode & 0o777) for x in p.rglob("*") if not x.name.startswith(".gosync-stage-")}
    check("complete final directory equality", lambda: manifest(peers[0]) == manifest(peers[1]) == manifest(peers[2]))
    shutdown_started = time.time()
    compose("stop")
    status = [json.loads(line) for line in compose("ps", "-a", "--format", "json").splitlines() if line]
    check("metrics exported on shutdown", lambda: all((root / n / "state/metrics.json").stat().st_mtime >= shutdown_started and json.loads((root / n / "state/metrics.json").read_text())["scan_read_bytes"] > 0 for n in "abc"))
    check("all peers shut down cleanly", lambda: len(status) == 3 and all(p["ExitCode"] == 0 for p in status))
finally:
    try:
        (root / "compose.log").write_text(compose("logs", "--no-color"))
    finally:
        compose("down", "--remove-orphans", "--rmi", "local")
    (root / "results.json").write_text(json.dumps(results, indent=2))
    print(f"Logs and results: {root}", flush=True)
