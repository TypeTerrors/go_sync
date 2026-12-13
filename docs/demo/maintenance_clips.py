"""Permanent-workspace checks, offline recovery and external file markers."""

import json
import os
import signal
import time
from hashlib import sha256

from clips import Clip
from command_clips import note
from commands import execute, shell
from folder_clips import matching
from peer_lab import Lab, until
from permanent_lab import PermanentLab

TITLES = {
    "F69": "Create a private signing authority",
    "F70": "Issue a separate device identity",
    "F71": "Set up a permanent shared folder",
    "F72": "Check a workspace before starting it",
    "F73": "Distinguish fresh status from a stale report",
    "F74": "Ask the running folder service for a rescan",
    "F75": "Read a stopped workspace’s manifest",
    "F76": "Check the disk against saved revisions",
    "F77": "Find a file’s retained versions",
    "F78": "Recover a retained version",
    "F79": "Recover a conflicting edit",
    "F80": "Retire expired history on a stopped peer",
    "F81": "Mark a finished external download",
    "F82": "Check the file against its completion marker",
}
INIT = "gosync init --config Sync.json --sync-folder Shared --folder-id Studio --state-dir State --identity Identity"
ISSUE = "gosync trust issue --authority Issuer --name Atlas --out Identity --days 365"
CONFIG = "gosync config --config Sync.json | jq "
STATUS = "gosync status --state-dir State | jq "
FOLDER = " --sync-folder Shared --state-dir State"
HISTORY = "gosync history" + FOLDER + " --path Notes.txt"
VERIFY = "gosync verify" + FOLDER
MARKER = "Notes.txt.gosync-complete.json"
CHECK = "gosync verify-complete --file Notes.txt"


def maintenance(binary, topic):
    if topic in ("F81", "F82"):
        marker(binary, topic)
    elif int(topic[1:]) < 73:
        setup(binary, topic)
    else:
        with PermanentLab(binary) as lab:
            lab.pair()
            a = lab.folder("Atlas") / "Notes.txt"
            b = lab.folder("Studio") / a.name
            a.write_text("Rough cut\n")
            until("first copy", lambda: matching(b, a.read_bytes()))
            if topic in ("F73", "F74"):
                online(lab, topic)
            else:
                stopped(lab, topic, a, b)


def setup(binary, topic):
    with Lab(binary) as lab:
        lab.setup(["Atlas"])
        home = lab.home("Atlas")
        authority = home / "Issuer"
        identity = home / "Identity"
        if topic != "F69":
            lab.run("Atlas", "trust", "init", "--out", "Issuer")
        if topic in ("F71", "F72"):
            lab.run("Atlas", *ISSUE.split()[1:])
        if topic == "F72":
            (home / "Shared").mkdir()
            lab.run("Atlas", *INIT.split()[1:])
        pre = {
            "F69": "Use a trusted computer and a new private directory outside shared folders. This advanced setup is for a permanent workspace.",
            "F70": "On the issuing computer, use the private authority from the previous step. Generate a unique directory for each device.",
            "F71": "Use the identity issued for this computer. Shared will be empty. Put the private state and identity outside it.",
            "F72": "Use your own configuration. This workspace has never been started.",
        }
        with shell(lab) as ui:
            c = Clip(binary, topic, TITLES[topic], ui, prerequisite=pre[topic])
            if topic == "F69":
                execute(c, "umask 077", "Limit new files in this shell to this account.")
                execute(
                    c,
                    "gosync trust init --out Issuer",
                    "Create the group and note its public CA fingerprint.",
                    "Created authority",
                )
                execute(
                    c,
                    "ls -ld Issuer",
                    "Check the directory permissions. Keep the authority private.",
                    "drwx------",
                )
                root = authority
                expected = {"ca.pem", "ca-key.pem"}
                result = "The private authority stayed on the issuing computer. Transfer only the separate identity issued to a device."
            elif topic == "F70":
                execute(c, "ls -ld Issuer", "Check that the private authority is available.", "drwx------")
                execute(
                    c,
                    ISSUE,
                    "Issue a one-year identity for this device in a new directory.",
                    "Created peer Atlas",
                )
                execute(
                    c,
                    "ls -ld Identity",
                    "Move only Identity through a secure private channel.",
                    lambda s: s.count("drwx------") == 2,
                )
                root = identity
                expected = {"ca.pem", "peer.pem", "peer-key.pem"}
                result = "The device directory contains the public CA certificate and a unique device certificate and key. It excludes the authority key."
            else:
                if topic == "F71":
                    execute(c, "mkdir Shared", "Create an empty folder for the shared files.")
                    execute(
                        c,
                        INIT,
                        "Set a common folder ID, separate state and this peer’s identity.",
                        "Mutual TLS enabled",
                    )
                execute(
                    c,
                    CONFIG + "'{folder_id,folder,state_dir}'",
                    "Check the shared folder and separate private state.",
                    "/Atlas/State",
                )
                execute(
                    c,
                    CONFIG + "'{insecure,receive_mode,receive_folder}'",
                    "Check transport security and the temporary transfer inbox.",
                    '"insecure": false',
                )
                cfg = lab.command("Atlas", "config", "--config", "Sync.json")
                assert (
                    not cfg["insecure"]
                    and cfg["folder_id"] == "Studio"
                    and cfg["folder"] == str(home / "Shared")
                )
                assert cfg["state_dir"] == str(home / "State") and not (home / "State" / "MANIFEST").exists()
                c.finish(
                    "Sync.json resolves to the expected folders with mutual TLS enabled. The state database has not been opened."
                )
                return
            assert {p.name for p in root.iterdir()} == expected
            assert root.stat().st_mode & 0o077 == 0
            assert all(p.stat().st_mode & 0o077 == 0 for p in root.glob("*-key.pem"))
            c.finish(result)


def online(lab, topic):
    def state():
        return lab.command("Atlas", "status", "--state-dir", "State")

    until("live file count", lambda: state()["files"] == 1)
    with shell(lab) as ui:
        if topic == "F73":
            c = Clip(
                lab.binary,
                topic,
                TITLES[topic],
                ui,
                prerequisite="This example briefly suspends a disposable folder service to show a stale report. Read your own status without interrupting the service.",
            )
            check = STATUS + "'{running,stale,updated,files}'"
            execute(c, check, "Read the snapshot time. The running service is reporting.", '"stale": false')
            process = lab.processes["Atlas"]
            process.send_signal(signal.SIGSTOP)
            try:
                until("five seconds without reports", lambda: state()["stale"], 9)
                execute(
                    c,
                    check,
                    "After five seconds without updates, check stale as well as running.",
                    '"stale": true',
                )
            finally:
                process.send_signal(signal.SIGCONT)
            until("reports recovered", lambda: not state()["stale"])
            execute(
                c,
                check,
                "The timestamp advances as reporting resumes.",
                lambda s: s.count('"stale": false') == 2,
            )
            assert state()["running"] and state()["pid"] == process.pid
            c.finish(
                "The same peer resumed reporting. A stale snapshot by itself cannot confirm the current state.",
                poster=1,
            )
        else:
            c = Clip(
                lab.binary,
                topic,
                TITLES[topic],
                ui,
                prerequisite="The permanent workspace must be running and reporting fresh status.",
            )
            check = STATUS + "'{running,stale,last_scan,files}'"
            prev = state()["last_scan"]
            execute(c, check, "Confirm that the folder service is running.", '"stale": false')
            execute(
                c,
                "gosync rescan --state-dir State --wait 30s",
                "Wait for the service to acknowledge the scan.",
                "rescan completed",
            )
            until("new scan", lambda: state()["last_scan"] != prev)
            execute(
                c, check, "Review the last scan and the file count.", lambda s: s.count('"last_scan"') == 2
            )
            assert not list((lab.home("Atlas") / "State" / "commands").glob("*.request"))
            c.finish("The running peer completed the scan and acknowledged the request.")


def stopped(lab, topic, a, b):
    history = topic in ("F77", "F78", "F80")
    old = a.read_bytes()
    if history:
        b.write_text("Final cut\n")
        until("retained edit", lambda: matching(a, b.read_bytes()))
    if topic == "F79":
        for name in lab.names:
            lab.stop(name)
        a.write_text("Atlas edit\n")
        b.write_text("Studio edit\n")
        for name in lab.names:
            lab.start(name)
        base = a.parent / ".gosync-conflicts"
        data = until("two offline edits", lambda: next(base.glob("*/data"), None))
        until("conflict details", lambda: (data.parent / "details.json").exists())
        until("sync conflict", lambda: matching(a, b.read_bytes()) and a.read_bytes() != data.read_bytes())
        assert {a.read_text(), data.read_text()} == {"Atlas edit\n", "Studio edit\n"}
    for name in lab.names:
        lab.stop(name)
    if history:
        versions = lab.command("Atlas", *HISTORY.split()[1:])
        assert len(versions) == 1 and versions[0]["hash"] == sha256(old).hexdigest()
        if topic == "F80":
            # Only the synthetic backup's clock is aged. Pruning and all
            # subsequent reads use the unmodified installed CLI.
            expired = time.time() - 31 * 86400
            os.utime(lab.home("Atlas") / "State" / "versions" / versions[0]["id"], (expired, expired))
    pre = "Stop the workspace’s service and confirm the paths first. These examples use a disposable folder and private state. "
    pre += {
        "F75": "Inspect reads the stored revision even if the file has changed since the last sync.",
        "F76": "The sample file changes after the first check. Investigate unexpected differences before restarting.",
        "F77": "Studio replaced Notes.txt. Atlas retained the previous contents.",
        "F78": "Back up the workspace before restoring. There is just one retained version in this example. With several, review each ID and select the intended entry.",
        "F79": "The two peers edited Notes.txt while offline. Here both versions contain text. Restore only a reviewed file conflict. Back up first.",
        "F80": "Pruning is irreversible. Back up and review history before choosing an age. The single test backup has a simulated age of 31 days.",
    }[topic]
    with shell(lab) as ui:
        c = Clip(lab.binary, topic, TITLES[topic], ui, prerequisite=pre)
        execute(
            c,
            "gosync peer status --config Sync.json",
            "Confirm the selected workspace is stopped.",
            "Stopped",
        )
        if topic == "F75":
            inspect = "gosync inspect" + FOLDER
            execute(
                c,
                inspect + " | jq '.files[] | {file_name,file_size,revision}'",
                "Check the stored path, byte count and revision.",
                "Notes.txt",
            )
            execute(
                c,
                inspect + " | jq -r '.files[].hash'",
                "Read the digest of the recorded contents.",
                sha256(old).hexdigest(),
            )
            c.finish("The stored size and digest matched the original Notes.txt.")
        elif topic == "F76":
            execute(c, VERIFY, "An empty list means the disk matches saved revisions.", "[]")
            a.write_text("Edited while stopped\n")
            execute(
                c,
                VERIFY,
                "An offline edit now appears as a difference.",
                "differs from saved revision",
                success=False,
            )
            execute(
                c,
                "cat Shared/Notes.txt",
                "Review the change before restarting the host.",
                "Edited while stopped",
            )
            assert (
                lab.command("Atlas", "inspect", *FOLDER.split())["files"][0]["hash"]
                == sha256(old).hexdigest()
            )
            c.finish(
                "The second verification returned a nonzero exit code. It left both the edit and saved revision intact.",
                poster=2,
            )
        elif topic == "F77":
            execute(c, "cat Shared/Notes.txt", "Read the current copy in this text example.", "Final cut")
            execute(
                c,
                HISTORY + " | jq '.[] | {bytes,retained}'",
                "Use the original relative path to look up older copies.",
                '"retained"',
            )
            execute(
                c,
                HISTORY + " | jq -r '.[].id'",
                "Keep the full ID for the version you want.",
                versions[0]["id"][:64],
            )
            c.finish(
                "The earlier copy appeared with its retention time, size and full version ID. The current file was unchanged."
            )
        elif topic == "F78":
            execute(
                c,
                HISTORY + " | jq '.[] | {id,retained}'",
                "Review the full version ID and retention time.",
                '"retained"',
            )
            execute(
                c,
                "version=$(" + HISTORY + " | jq -er '.[0].id')",
                "This example has one version. Select that reviewed entry.",
            )
            execute(
                c,
                'echo "$version"',
                "Compare the stored ID before proceeding.",
                lambda s: s.count(versions[0]["id"][:64]) == 2,
            )
            execute(
                c,
                "gosync restore" + FOLDER + ' --path Notes.txt --version "$version"',
                "Restore the selected bytes as a new edit.",
            )
            execute(c, "cat Shared/Notes.txt", "Read the recovered contents.", "Rough cut")
            assert a.read_bytes() == old
            assert sha256(b.read_bytes()).hexdigest() in {
                v["hash"] for v in lab.command("Atlas", *HISTORY.split()[1:])
            }
            publish(lab, a, b)
            c.finish(
                "Atlas retained the replaced contents. After restarting, the restored version synchronized to Studio."
            )
        elif topic == "F79":
            execute(
                c,
                "ls Shared/.gosync-conflicts",
                "Identify the conflict directory by its full ID.",
                data.parent.name,
            )
            note(c, "id", data.parent.name, "Use the ID of the conflict you plan to inspect.")
            execute(
                c,
                "jq '{path,deleted,directory}' Shared/.gosync-conflicts/\"$id\"/details.json",
                "Check the original path and confirm a file edit.",
                '"directory": false',
            )
            chosen = data.read_text()
            execute(
                c,
                'cat Shared/Notes.txt Shared/.gosync-conflicts/"$id"/data',
                "Compare the current text with the preserved edit below it.",
                chosen.strip(),
            )
            execute(
                c,
                "gosync restore" + FOLDER + ' --conflict "$id"',
                "Restore the reviewed file at its original path.",
            )
            execute(
                c,
                "cat Shared/Notes.txt",
                "Confirm that the preserved edit is now the active copy.",
                lambda s: s.count(chosen.strip()) == 2,
            )
            assert a.read_text() == chosen and data.read_text() == chosen
            publish(lab, a, b)
            c.finish("The restored edit synchronized after restart. The conflict record remained available.")
        elif topic == "F80":
            execute(c, HISTORY + " | jq '.[].retained'", "Review the recorded retention time.")
            execute(
                c,
                "gosync prune" + FOLDER + " --older-than 720h | jq .",
                "Retire history older than 30 days. Check the counts.",
                '"backups_removed": 1',
            )
            execute(c, HISTORY, "Check the retained history again.", "[]")
            execute(
                c,
                VERIFY,
                "Verify that the current file still matches.",
                lambda s: sum(line.strip() == "[]" for line in s.splitlines()) == 2,
            )
            assert not lab.command("Atlas", *HISTORY.split()[1:]) and a.read_bytes() == b.read_bytes()
            c.finish("One expired backup was removed. The current Notes.txt passed verification.")
        else:
            raise ValueError(topic)


def publish(lab, a, b):
    for name in lab.names:
        lab.start(name)
    expected = a.read_bytes()
    until("restored version syncs", lambda: matching(b, expected))
    assert a.read_bytes() == expected


def marker(binary, topic):
    with Lab(binary) as lab:
        lab.setup(["Atlas"])
        file = lab.home("Atlas") / "Notes.txt"
        file.write_text("Final cut\n")
        if topic == "F82":
            lab.run("Atlas", "complete", "--file", file)
        with shell(lab) as ui:
            c = Clip(
                binary,
                topic,
                TITLES[topic],
                ui,
                prerequisite="Use with a separate writer in a synchronized folder. Close the writer before marking completion. A marker can arrive before the file.",
            )
            if topic == "F81":
                execute(c, "ls -l Notes.txt", "Check the file after the writer has closed it.")
                execute(
                    c,
                    "gosync complete --file Notes.txt",
                    "Create a sidecar beside the finished file.",
                    MARKER,
                )
                execute(
                    c,
                    "cat " + MARKER,
                    "Check the name, size and SHA-256 in the sidecar.",
                    sha256(file.read_bytes()).hexdigest(),
                )
                assert json.loads((file.parent / MARKER).read_text())["size"] == file.stat().st_size
                lab.run("Atlas", "verify-complete", "--file", file)
                c.finish(
                    "The marker describes the closed file. Verify the bytes on each receiver before using them."
                )
            else:
                execute(c, "ls Notes.txt*", "Wait for both the data file and its sidecar.", MARKER)
                execute(c, CHECK, "Check the actual local file against the marker.", "verified")
                file.write_text("New draft\n")
                execute(
                    c,
                    CHECK,
                    "A later edit fails even though the size is unchanged.",
                    "does not match completion marker",
                    success=False,
                )
                assert json.loads((file.parent / MARKER).read_text())["size"] == file.stat().st_size
                c.finish(
                    "The first check passed. After a same-size edit the old marker failed verification. Wait for the completed version and verify again."
                )
