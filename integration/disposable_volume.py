"""Exercise the underlying mount point when a receiver's volume disappears.

Run only inside docs/demo/isolated.sh. Each object owns a temporary directory
inside a disposable peer home and mounts only a fresh, private tmpfs.
"""

from contextlib import contextmanager
import os
from pathlib import Path
import subprocess


@contextmanager
def drive(lab, who="Studio"):
    if os.environ.get("GOSYNC_PRIVATE_LAN") != "1" or not hasattr(os, "getuid") or os.getuid() != 0:
        raise RuntimeError("Use docs/demo/isolated.sh in a disposable user and mount namespace.")
    parent = os.environ.get("GOSYNC_PARENT_MOUNT_NS")
    if (
        not parent
        or os.readlink("/proc/self/ns/mnt") == parent
        or Path("/proc/self/uid_map").read_text().split()[2:] != ["1"]
    ):
        raise RuntimeError("Test requires private user and mount namespaces")
    active = lab.home(who) / "Vault"
    parked = lab.root / "Parked"
    active.mkdir()
    parked.mkdir()
    subprocess.run(
        ["mount", "-t", "tmpfs", "-o", "size=256M,nodev,noexec,nosuid,mode=0700", "tmpfs", active], check=True
    )
    try:
        assert active.is_mount() and active.stat().st_dev != lab.root.stat().st_dev

        def connect(available):
            src, dst = (parked, active) if available else (active, parked)
            assert src.is_mount() and not dst.is_mount() and not list(dst.iterdir())
            subprocess.run(["mount", "--move", src, dst], check=True)
            assert dst.is_mount() and not src.is_mount()

        yield active, connect
    finally:
        for target in (active, parked):
            if target.is_mount():
                subprocess.run(["umount", target], check=True)
