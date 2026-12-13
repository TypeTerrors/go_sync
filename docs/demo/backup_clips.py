"""Offline backup and restore drill using a stopped mTLS replica and a clean home."""
import os
import shutil
from datetime import datetime, timedelta, timezone
from hashlib import sha256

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
        if topic in ("F98", "F99"):
            encrypted(lab, binary, topic, content)
            return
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


def continued(clip, command, option, *args, **kwargs):
    # Keep option names whole on the terminal and provide a single
    # copyable shell command in the text guide.
    prefix, rest = command.split(" " + option, 1)
    execute(clip, prefix + " \\\n  " + option + rest, *args, **kwargs)
    clip.steps[-1]["command"] = command


def encrypted(lab, binary, topic, content):
    lab.setup(["Rescue"])
    backup_host, rescue = lab.home("Studio"), lab.home("Rescue")
    recipient = rescue / "Keys/recipient.txt"
    archive = backup_host / "copy.tar.age"
    create = BACKUP + ".age --age-recipients recipient.txt"
    if topic == "F98":
        with shell(lab, "Rescue") as ui:
            c = Clip(binary, topic, "Create an encrypted backup", ui,
                     prerequisite="Start on an offline recovery computer. Studio is a separate, stopped replica that already has the latest project.")
            execute(c, "gosync backup keygen --out Keys",
                    "On Rescue, create the recovery key outside every synced folder.", "Keep identity.key offline", ms=3800)
            execute(c, "ls Keys", "Keep identity.key offline. Send only recipient.txt to Studio.",
                    "recipient.txt", ms=3500)
        shutil.copyfile(recipient, backup_host / "recipient.txt")
        with shell(lab, "Studio") as ui:
            c.ui = ui
            execute(c, "ls recipient.txt", "Switch to Studio. Confirm the public file arrived.",
                    "recipient.txt", ms=3200)
            execute(c, "gosync verify --sync-folder Shared --state-dir State",
                    "Check the stopped replica. An empty list means no differences.", "[]", ms=3100)
            execute(c, 'point=$(date -u +%Y-%m-%dT%H:%M:%SZ) && echo "$point"',
                    "Record the verified recovery point in UTC.", ms=3200)
            continued(c, create, "--out", "Encrypt to the public key. Keep the printed SHA-256 separately.", ms=4600)
            assert sha256(archive.read_bytes()).hexdigest() in ui.text()
            assert archive.read_bytes().startswith(b"age-encryption.org/v1\n")
            assert not (backup_host / "Keys/identity.key").exists()
            c.finish("Store the encrypted copy offsite. Save its name, time and checksum in a separate trusted record.")
        return

    lab.run("Rescue", "backup", "keygen", "--out", "Keys")
    shutil.copyfile(recipient, backup_host / "recipient.txt")
    point = datetime.now(timezone.utc)
    digest = lab.run("Studio", *create.split()[1:]).stdout.strip()
    assert sha256(archive.read_bytes()).hexdigest() == digest
    shutil.copyfile(archive, rescue / archive.name)
    assert not (rescue / "State").exists()

    def utc(instant):
        return instant.strftime("%Y-%m-%dT%H:%M:%SZ")

    check = 'gosync backup check --archive copy.tar.age --sha256 "$digest" --max-age 75m --captured-at '
    restore = 'gosync recover --archive copy.tar.age --sha256 "$digest" --out Restored'
    with shell(lab, "Rescue", digest=digest, point=utc(point), old=utc(point-timedelta(hours=2))) as ui:
        c = Clip(binary, topic, "Check and recover an encrypted backup", ui,
                 prerequisite="On a clean recovery computer, set digest and point from a trusted record. The example also sets old to two hours ago to test a missed hourly backup.")
        execute(c, 'echo "$point  $digest"', "Use the saved capture time and digest from the trusted record.", digest, ms=3300)
        continued(c, check + '"$old"', "--max-age", "Simulate a missed hourly backup. The check fails after 75 minutes.",
                "backup overdue", success=False, ms=3900)
        continued(c, check + '"$point"', "--max-age", "Check the real recovery point and stored bytes without using a key.",
                "SHA-256 matches", ms=3900)
        execute(c, restore, "The encrypted archive needs its offline key.", "use --age-identity",
                success=False, ms=3100)
        continued(c, restore + " --age-identity Keys/identity.key", "--age-identity",
                "Use the key on Rescue. Restore into a new directory.", ms=4200)
        execute(c, "cat Restored/price.go", "Check the result and run the project tests before sharing.",
                "const Price = 25", ms=3500)
        assert (rescue / "Restored/price.go").read_bytes() == content
        c.finish("Take the recovery key offline again. Seed a new group from the verified result.", poster=5)
