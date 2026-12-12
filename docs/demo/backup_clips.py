"""Offline backup and restore drill using a stopped mTLS replica and a clean home."""
from hashlib import sha256
import os
import shutil

from clips import Clip
from commands import execute, shell
from peer_lab import until
from permanent_lab import PermanentLab

BACKUP = "gosync backup --sync-folder Shared --state-dir State --out copy.tar"
RECOVER = 'gosync recover --archive copy.tar --sha256 "$digest" --out Restored'


def backup(binary, topic):
    if os.getenv("GOSYNC_PRIVATE_LAN") != "1":
        raise RuntimeError("Use docs/demo/isolated.sh for the disposable LAN")
    with PermanentLab(binary) as lab:
        lab.pair()
        name = "price.go"
        content = b"package shop\n\nconst Price = 25\n"
        original = lab.folder("Atlas") / name
        replica = lab.folder("Studio") / name
        original.write_bytes(content)
        until("project replica", lambda: replica.is_file() and replica.read_bytes() == content)
        # A running database must not be exported. Only stop disposable hosts.
        assert lab.run("Studio", *BACKUP.split()[1:], check=False).returncode
        lab.stop("Atlas")
        lab.stop("Studio")
        archive = lab.home("Studio") / "copy.tar"
        assert not archive.exists()
        if topic == "F96":
            with shell(lab, "Studio") as ui:
                c = Clip(binary, topic, "Back up a project and test recovery", ui,
                         prerequisite="Stop a current replica. Use a private backup location outside all synced folders. This drill uses disposable files.")
                execute(c, "gosync verify --sync-folder Shared --state-dir State",
                        "Check for offline changes. An empty list means none.", "[]")
                execute(c, 'digest=$(' + BACKUP + ')', "Save a new archive and capture its SHA-256.", ms=3000)
                digest = sha256(archive.read_bytes()).hexdigest()
                execute(c, 'echo "$digest"', "Keep this checksum in a separate trusted record.", digest)
                execute(c, RECOVER, "Restore into a new directory without touching the replica.", ms=3200)
                execute(c, "cmp Shared/price.go Restored/price.go && echo Verified",
                        "Compare the recovered file with the original.", "Verified")
                assert (archive.parent / "Restored" / name).read_bytes() == content
                c.finish("The files match. Protect a separate copy of the archive offsite and repeat the drill periodically.", poster=4)
            return
        digest = lab.run("Studio", *BACKUP.split()[1:]).stdout.strip()
        assert digest == sha256(archive.read_bytes()).hexdigest()
        lab.setup(["Rescue"])
        home = lab.home("Rescue")
        shutil.copyfile(archive, home / "copy.tar")
        assert not (home / "State").exists()
        with shell(lab, "Rescue", digest=digest) as ui:
            c = Clip(binary, topic, "Recover on a clean computer", ui,
                     prerequisite="Copy the archive to a private directory. Set digest to the trusted SHA-256 from your backup record. No peer or database is required.")
            execute(c, "ls", "Start with only the archive in this working directory.", "copy.tar")
            execute(c, 'echo "$digest"', "Check the saved digest before restoring.", digest)
            execute(c, RECOVER, "Recover into a fresh directory outside any shared folder.", ms=3200)
            execute(c, "cat Restored/price.go", "Open the file and check the recovered project.", "const Price = 25")
            execute(c, RECOVER, "A second attempt refuses to overwrite this directory.", "choose a new recovery directory", success=False)
            assert (home / "Restored" / name).read_bytes() == content
            c.finish("The file is available without the old machines. Test the full project before seeding a new group.", poster=3)
