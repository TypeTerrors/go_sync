#!/usr/bin/env python3
"""Recover from a sealed copy on a second pair of isolated LAN test hosts."""

import hashlib
import json
import os
import re
import shutil
import subprocess
import tempfile
import time
from datetime import UTC, datetime, timedelta
from pathlib import Path

from project_lan import (
    GO,
    IGNORED,
    PROJECT,
    Group,
    inventory,
    invoke,
    parser_for_trial,
    wait,
)

MIB = 1 << 20
PAYLOAD = "payload.bin"


def timestamp(instant):
    return instant.isoformat(timespec="seconds").replace("+00:00", "Z")


def seconds(start):
    return round(time.monotonic() - start, 3)


def digest(path):
    h = hashlib.sha256()
    with path.open("rb") as f:
        while data := f.read(MIB):
            h.update(data)
    return h.hexdigest()


def capture(group, location, size):
    a, b = group.peers
    a.publish({**PROJECT, **dict.fromkeys(IGNORED, "local fixture\n")})
    payload = a.call("binary", name=PAYLOAD, size=size)
    group.initialize()
    group.start()
    group.check("all project files, application tests and executable bits before backup", PROJECT)
    expected = a.tracked()
    assert expected[PAYLOAD][0] == payload and b.call("manifest") == expected
    invoke(group.cli, "backup", "keygen", "--out", location / "offline")
    b.copy(location / "offline/recipient.txt", "recipient.txt")
    busy = b.project("archive", busy=True)
    assert "lock" in busy.lower(), busy
    b.stop()
    assert b.project("verify") == [] and b.call("manifest") == expected
    point = datetime.now(UTC)
    start = time.monotonic()
    checksum = b.project("archive", busy=False)
    assert re.fullmatch("[0-9a-f]{64}", checksum)
    vault = location / "vault"
    vault.mkdir(mode=0o700)
    archive = vault / "copy.tar.age"
    if b.ssh:
        invoke("scp", *b.options, f"{b.ssh}:{b.root}/copy.tar.age", archive)
    else:
        shutil.copyfile(Path(b.root) / "copy.tar.age", archive)
    assert digest(archive) == checksum
    with archive.open("rb") as f:
        assert f.readline() == b"age-encryption.org/v1\n"
    archive.chmod(0o400)
    vault.chmod(0o500)
    assert not os.access(archive, os.W_OK) and not os.access(vault, os.W_OK)
    record = {
        "sha256": checksum,
        "point": timestamp(point),
        "bytes": archive.stat().st_size,
        "backup_seconds": seconds(start),
        "payload_sha256": payload,
        "payload_bytes": size,
        "manifest": expected,
    }
    # Keep trusted information outside the archive store. A fresh file
    # timestamp alone cannot establish when the backed-up work was current.
    (location / "receipt.json").write_text(json.dumps(record))
    print(
        f"PASS · live export refused, replica stopped, {record['bytes']} encrypted bytes at {record['point']}",
        flush=True,
    )
    a.call("delete", name=GO)
    a.project("refresh")
    group.start()
    wait(
        "deletion on both original replicas",
        lambda: all(p.call("inspect", names=[GO])[GO] is None for p in group.peers),
    )
    group.stop()
    assert all(not p.call("status")["running"] for p in group.peers)
    print("PASS · deletion reached both old replicas, original services stopped", flush=True)


def refused(reason, *cmd):
    result = subprocess.run(cmd, check=False, capture_output=True, text=True, timeout=60)
    assert result.returncode and not result.stdout, result.stdout
    if reason:
        assert reason in result.stderr, result.stderr
    return result.returncode


def failures(cli, location):
    record = json.loads((location / "receipt.json").read_text())
    archive = location / "vault/copy.tar.age"
    key = location / "offline/identity.key"
    unavailable = location / "detached/copy.tar.age"
    check = [cli, "backup", "check", "--max-age", "75m", "--sha256", record["sha256"]]
    current = ["--captured-at", record["point"]]
    assert "SHA-256 matches" in invoke(*check, *current, "--archive", archive)
    stale = timestamp(datetime.now(UTC) - timedelta(hours=2))
    alerts = {
        "missed": refused("backup overdue", *check, "--captured-at", stale, "--archive", archive),
        "unavailable": refused("backup check failed", *check, *current, "--archive", unavailable),
    }
    altered = location / "damaged.tar.age"
    shutil.copyfile(archive, altered)
    altered.chmod(0o600)
    with altered.open("r+b") as f:
        f.seek(-1, os.SEEK_END)
        last = f.read(1)
        f.seek(-1, os.SEEK_END)
        f.write(bytes([last[0] ^ 1]))
    alerts["damaged"] = refused("SHA-256 mismatch", *check, *current, "--archive", altered)
    target = location / "retry"
    restore = [cli, "recover", "--out", target, "--sha256", record["sha256"]]
    refused(None, *restore, "--archive", unavailable, "--age-identity", key)
    refused("SHA-256 mismatch", *restore, "--archive", altered, "--age-identity", key)
    invoke(cli, "backup", "keygen", "--out", location / "unrelated")
    refused(
        "decrypt backup",
        *restore,
        "--archive",
        archive,
        "--age-identity",
        location / "unrelated/identity.key",
    )
    assert not target.exists() and not unavailable.parent.exists()
    print(
        "PASS · one-shot alerts for missed backup, unavailable media and corruption, wrong key rejected",
        flush=True,
    )
    # Wait for actual materialized bytes. Killing before the first digest
    # check or after publication would not test interrupted extraction.
    cmd = [*restore, "--archive", archive, "--age-identity", key]
    proc = subprocess.Popen(cmd, stdout=subprocess.PIPE, stderr=subprocess.PIPE)
    try:
        deadline = time.monotonic() + 30
        while proc.poll() is None and time.monotonic() < deadline:
            part = next(location.glob(".gosync-local-recover-*/" + PAYLOAD), None)
            if part and part.stat().st_size >= MIB:
                proc.kill()
                proc.wait(timeout=10)
                break
            time.sleep(0.001)
        else:
            raise AssertionError("did not observe a recovery in progress")
    finally:
        if proc.poll() is None:
            proc.kill()
        proc.communicate(timeout=10)
    assert proc.returncode < 0 and not target.exists()
    assert 0 < part.stat().st_size < record["payload_bytes"]
    invoke(*cmd)
    assert digest(target / PAYLOAD) == record["payload_sha256"]
    assert (target / GO).read_text() == PROJECT[GO]
    print(
        "PASS · interrupted extraction left the final name free, retry restored original bytes", flush=True
    )
    return alerts


def restore(args, location, old):
    start = time.monotonic()
    record = json.loads((location / "receipt.json").read_text())
    point = datetime.fromisoformat(record["point"])
    record["point_age_seconds"] = round((datetime.now(UTC) - point).total_seconds(), 3)
    fresh = Group(inventory(args.recovery_inventory), args.packages, args.port, args.explicit_peers)
    assert fresh.name != old.name and fresh.a.tools["cli"] == old.a.tools["cli"]
    assert (fresh.root / "ca/ca.pem").read_bytes() != (old.root / "ca/ca.pem").read_bytes()
    try:
        fresh.a.copy(location / "vault/copy.tar.age", "copy.tar.age")
        fresh.a.copy(location / "offline/identity.key", "identity.key")
        assert fresh.a.project("recover", point=record["point"], digest=record["sha256"])
        assert fresh.a.call("manifest") == record["manifest"] and fresh.a.compile(PROJECT)
        record["first_ready_seconds"] = seconds(start)
        print("PASS · recovered every hash, mode and test without the original peer database", flush=True)
        fresh.initialize()
        fresh.start()
        fresh.check("new authority, new folder ID and clean join, Go and TypeScript tests pass", PROJECT)
        for p in fresh.peers:
            assert p.call("manifest") == record["manifest"]
        record["both_ready_seconds"] = seconds(start)
        record["file_count"] = sum(value != "directory" for value in record.pop("manifest").values())
        record["build"] = fresh.a.tools["cli"]
        return record
    finally:
        fresh.stop()


def main():
    if not __debug__ or not os.getuid():
        raise SystemExit("Use an unprivileged account with assertions enabled")
    parser = parser_for_trial(__doc__)
    parser.add_argument(
        "--recovery-inventory",
        type=Path,
        required=True,
        help="two separate clean hosts, independent of the live pair",
    )
    parser.add_argument("--size-mib", type=int, default=64)
    args = parser.parse_args()
    if not 16 <= args.size_mib <= 256 or not 1 <= args.port <= 65535:
        parser.error("use 16–256 MiB and a valid port")
    origin = inventory(args.inventory)
    peers = origin + inventory(args.recovery_inventory)
    if len({p.get("ssh") for p in peers}) != 4 or len({p["address"] for p in peers}) != 4:
        parser.error("expected four separate disposable machines")
    os.umask(0o077)
    old = Group(origin, args.packages, args.port, args.explicit_peers)
    with tempfile.TemporaryDirectory(prefix="gs-recovery-") as tmp:
        location = Path(tmp)
        try:
            capture(old, location, args.size_mib * MIB)
            alerts = failures(old.cli, location)
            record = restore(args, location, old)
            record["alert_exit_codes"] = alerts
            assert record["point_age_seconds"] < 4 * 3600 and record["both_ready_seconds"] < 2 * 3600
            print("RESULT", json.dumps(record, sort_keys=True))
        finally:
            old.stop()
            if (location / "vault").exists():
                (location / "vault").chmod(0o700)


if __name__ == "__main__":
    main()
