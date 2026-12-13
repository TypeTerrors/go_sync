"""Advanced startup options and their effects in isolated, real workspaces."""

import json
import time
from pathlib import Path

from clips import Clip
from commands import execute, prompt, shell
from folder_clips import matching, targets
from peer_lab import MIB, Lab, until
from permanent_lab import PermanentLab
from transfer_clips import add

TITLES = {
    "F87": "Run a secure host without permanent sync",
    "F88": "Set a relay fanout and follow the next hop",
    "F89": "Limit work on a folder service",
    "F90": "Set reconciliation and repair intervals",
    "F91": "Keep temporary folders apart from downloads",
    "F92": "Publish existing files on the first peer",
    "F93": "Archive local files before joining",
}


def tuning(binary, topic):
    if topic in ("F92", "F93"):
        bootstrap(binary, topic)
    elif topic in ("F88", "F91"):
        standalone(binary, topic)
    elif topic in ("F87", "F89", "F90"):
        foreground(binary, topic)
    else:
        raise ValueError(topic)


def bootstrap(binary, topic):
    join = topic == "F93"
    action = "join" if join else "seed"
    with PermanentLab(binary) as lab:
        lab.prepare(skip_init=("Atlas",))
        a = lab.folder("Atlas") / "Notes.txt"
        b = lab.folder("Studio") / "Notes.txt"
        a.write_text("Original on Atlas\n")
        original = a.read_bytes()
        if join:
            b.write_text("Team copy\n")
        with shell(lab) as ui:
            c = Clip(
                binary,
                topic,
                TITLES[topic],
                ui,
                prerequisite="Back up first. This is a new workspace with existing local files and no sync history. Each peer has its own identity and uses the same folder ID. "
                + (
                    "Join moves existing local files into a private archive before receiving the shared copy."
                    if join
                    else "Seed publishes the current files to the group when sync starts."
                ),
            )
            execute(
                c,
                "cat Shared/Notes.txt",
                "Inspect the existing local file before initialization.",
                "Original on Atlas",
            )
            cmd = (
                "gosync init --config Sync.json --identity Identity --sync-folder Shared --folder-id Studio --state-dir State --bootstrap "
                + action
            )
            prompt(c, cmd, "Review the path and the one-time " + action + " policy.")
            c.press(
                "Enter",
                "Initialize the new history using the existing device identity.",
                "Mutual TLS enabled",
                ms=3100,
            )
            config = json.loads(lab.config("Atlas").read_text())
            assert "bootstrap" not in config
            if join:
                (archive,) = (lab.folder("Atlas")).glob(".gosync-local-prejoin-*")
                assert not a.exists() and (archive / a.name).read_bytes() == original
                execute(
                    c,
                    "ls -A Shared",
                    "Locate the private archive before allowing shared edits.",
                    archive.name,
                )
                execute(
                    c,
                    "cat Shared/.gosync-local-prejoin-*/Notes.txt",
                    "Check the original file inside the private archive.",
                    "Original on Atlas",
                )
            else:
                execute(c, "ls Shared", "The original file stays in the published folder.", "Notes.txt")
                assert a.read_bytes() == original and not list(a.parent.glob(".gosync-local-prejoin-*"))
            lab.start("Studio", *(["--bootstrap", "seed"] if join else []))
            lab.start(
                "Atlas",
                "--no-mdns",
                "--no-dht",
                "--port",
                str(lab.ports["Atlas"]),
                "--peers",
                "127.0.0.1:" + str(lab.ports["Studio"]),
            )
            if join:
                until("team copy received", lambda: matching(a, b"Team copy\n"))
                execute(
                    c,
                    "cat Shared/Notes.txt",
                    "After both services start, check the shared version.",
                    "Team copy",
                )
                assert (
                    not list(b.parent.glob(".gosync-local-prejoin-*"))
                    and (archive / a.name).read_bytes() == original
                )
                c.finish(
                    "The group’s copy arrived at Notes.txt. The pre-join copy stayed private on Atlas.",
                    poster=3,
                )
            else:
                until("seed published", lambda: matching(b, original))
                with shell(lab, "Studio") as other:
                    c.ui = other
                    execute(
                        c,
                        "cat Shared/Notes.txt",
                        "Once both services start, check the file on Studio.",
                        "Original on Atlas",
                    )
                    c.finish(
                        "Studio received the file from Atlas. The seed decision applies only during initialization.",
                        poster=2,
                    )


def standalone(binary, topic):
    limited = topic == "F88"
    with Lab(binary, size=12 * MIB) as lab:
        lab.setup(["Atlas", "Studio", "Mini"] if limited else ["Atlas", "Studio"])
        lab.feed.limit = 5 * MIB
        lab.reservations.pop("Atlas").close()
        with shell(lab) as ui:
            c = Clip(
                binary,
                topic,
                TITLES[topic],
                ui,
                prerequisite="Start on a stopped, paired downloads profile. "
                + (
                    "In this lab Mini connects through Studio. A fanout of one prefers a single child per relay. The default is two."
                    if limited
                    else "Films will receive downloads and Takes will receive one subfolder per temporary transfer. Use distinct private paths."
                ),
            )
            if limited:
                execute(
                    c,
                    "gosync peer start --name Atlas --fanout 1 --no-mdns --no-dht",
                    "Prefer one child and use explicit addresses for this example.",
                    "Direct addresses",
                )
            else:
                execute(c, "mkdir Films Takes", "Prepare independent folders on this receiving computer.")
                execute(
                    c,
                    "gosync peer start --name Atlas --folder ~/Films --incoming-folder ~/Takes --receive-mode automatic",
                    "Choose separate inboxes and accept transfers automatically.",
                    "/Atlas/Films",
                )
            state = lab.command("Atlas", "peer", "status")
            lab.ports["Atlas"] = state["port"]
            studio = lab.start("Studio", "Atlas")["device"]["id"]
            until("Studio", lambda: lab.downloads("Atlas", "list")["peers"])
            if limited:
                mini = lab.start("Mini", "Studio")["device"]["id"]
                execute(
                    c,
                    "gosync peer status --json | jq '{fanout,discovery,port}'",
                    "Check the preference and the local listener.",
                    '"fanout": 1',
                )
                execute(c, "gosync downloads list", "Check that Studio is connected to Atlas.", "Studio")
                job = add(lab, "Crossing")
                partial = until("relay", lambda: lab.job("Mini", job, minimum=4 * MIB))
                assert next(p for p in partial["progress"] if p["id"] == mini)["parent"] == studio
                assert lab.job("Atlas", job)["state"] != "complete"
                prompt(c, "gosync --mode=terminal", "Open the live view during a download.")
                c.press("Enter", "Studio relays verified chunks to Mini.", "Mini")
                c.press("Esc", "Leave text entry.")
                c.press("3", "Follow the two hops under Atlas.", "Mini")
                lab.feed.limit = lab.feed.size
                lab.verify(job, "Atlas", "Studio", "Mini")
                c.show("Ready", "All three peers finished using one upstream request.", "All copies ready")
                assert sum(lab.feed.hits.values()) == 1 and state["fanout"] == 1
                c.finish(
                    "Mini received verified bytes from Studio before Atlas finished. Each full file matched the source.",
                    poster=-2,
                )
            else:
                execute(
                    c,
                    "gosync peer status --json | jq '{downloads:.downloads.folder,transfer_folder}'",
                    "Read both saved paths before starting a transfer.",
                    "/Atlas/Takes",
                )
                lab.feed.limit = lab.feed.size
                job = add(lab, "Sunrise", "Studio")
                lab.verify(job, "Studio", "Atlas")
                assert Path(lab.job("Atlas", job)["path"]).parent == lab.home("Atlas") / "Films"
                source = lab.home("Studio") / "Clips"
                source.mkdir()
                file = source / "Notes.txt"
                file.write_text("Scene 3\n")
                sid = lab.command(
                    "Studio",
                    "session",
                    "create",
                    "--source",
                    source,
                    "--peer",
                    "127.0.0.1:" + str(lab.ports["Atlas"]),
                )["id"]
                root = targets(lab, sid, ["Atlas"], file)[0]
                assert root.parent == lab.home("Atlas") / "Takes"
                execute(c, "ls Films", "Studio’s download arrives in Films.", "Sunrise.bin")
                execute(
                    c,
                    "find Takes -name Notes.txt",
                    "The temporary session gets a separate directory in Takes.",
                    str(root.name) + "/Notes.txt",
                )
                c.finish(
                    "Both transfers arrived automatically. The verified download and the folder session used the two different inboxes."
                )


def foreground(binary, topic):
    commands = {
        "F87": "gosync --sessions-only --state-dir State --device-name Atlas --receive-folder ~/Incoming --port 0 --no-mdns --tls-ca Identity/ca.pem --tls-cert Identity/peer.pem --tls-key Identity/peer-key.pem",
        "F89": "gosync --config Sync.json --transfers 1 --upload-limit 262144 --transfer-quantum 131072 --chunk-size 64",
        "F90": "gosync --config Sync.json --sync-interval 2s --repair-interval 30s --debug",
    }
    tips = {
        "F87": "Use a private identity issued to this device and a distinct state directory. The example uses explicit addresses. The private key always stays on this host.",
        "F89": "Use two shells. The example limits folder uploads to 256 KiB per second of payload, one transfer per direction, 128 KiB before yielding and 64 KiB chunks. It does not set a limit on the upstream download client.",
        "F90": "Use two shells. Here reconciliation runs every two seconds, with periodic full verification after 30 seconds. Watchers can trigger earlier scans. Keep debug output private and omit --debug in daily use.",
    }
    with PermanentLab(binary) as lab:
        lab.prepare()
        lab.reservations.pop("Atlas").close()
        config_before = lab.config("Atlas").read_bytes()
        if topic == "F89":
            lab.start("Studio")
        with shell(lab) as ui:
            c = Clip(binary, topic, TITLES[topic], ui, prerequisite=tips[topic])
            if topic == "F87":
                execute(
                    c,
                    "ls -d Identity",
                    "Check the private identity directory without opening keys.",
                    "Identity",
                )
            elif topic == "F89":
                execute(
                    c,
                    "gosync --help 2>&1 | grep -A1 -E '^  -(transfers|upload-limit|transfer-quantum) '",
                    "Check units and default limits in help.",
                    "Aggregate outgoing",
                )
            else:
                execute(
                    c,
                    "gosync config --config Sync.json --sync-interval 2s | jq '.sync_interval / 1e9'",
                    "Check the effective reconciliation period in seconds.",
                    "2",
                )
            prompt(c, commands[topic], "Review the options before starting this foreground host.")
            c.press(
                "Enter",
                "Start the process and wait for its listening port.",
                "permanent synchronization=" + ("false" if topic == "F87" else "true"),
                ms=2900,
            )

            def state():
                return lab.command("Atlas", "peer", "status", "--state-dir", "State")

            live = until("ready", lambda: s if (s := state())["running"] else None)
            assert live["permanent"]["running"] == (topic != "F87")
            with shell(lab) as other:
                c.ui = other
                if topic == "F87":
                    execute(
                        c,
                        "gosync peer status --state-dir State",
                        "Inspect the host from a second shell.",
                        "permanent sync unconfigured",
                    )
                    execute(
                        c,
                        "gosync session list --state-dir State --timeout 5s | jq '.device.name'",
                        "Read the temporary transfer identity.",
                        "Atlas",
                    )
                    assert not live["insecure"] and not live["permanent"]["configured"]
                    result = "The host answered both commands without configuring permanent sync. The original shell stopped it."
                elif topic == "F89":
                    execute(
                        c,
                        "gosync peer status --config Sync.json",
                        "Check that permanent sync is running in a second shell.",
                        str(live["pid"]),
                    )
                    file = lab.folder("Atlas") / "Samples.bin"
                    file.write_bytes(lab.feed.block * 4)
                    copy = lab.folder("Studio") / file.name
                    until("limited file synchronized", lambda: matching(copy, file.read_bytes()))
                    c.ui = ui
                    # Show the receiver separately to preserve the live source terminal.
                    with shell(lab, "Studio") as receiver:
                        c.ui = receiver
                        execute(
                            c,
                            "wc -c Shared/Samples.bin",
                            "Read the delivered byte count on Studio.",
                            str(file.stat().st_size),
                        )
                    result = "The service accepted the explicit limits. Studio received the complete file with matching contents."
                else:
                    check = "gosync status --state-dir State | jq '{running,last_scan}'"

                    def last():
                        return lab.command("Atlas", "status", "--state-dir", "State")["last_scan"]

                    execute(c, check, "Read the latest completed scan in a second shell.", '"running": true')
                    prev = last()
                    # Allow a full reconciliation interval, even if a watcher
                    # scan also ran right after startup.
                    time.sleep(2.1)
                    until("next scan", lambda: last() != prev)
                    execute(
                        c,
                        check,
                        "Confirm that the scan timestamp advances.",
                        lambda s: s.count('"last_scan"') == 2,
                    )
                    assert state()["pid"] == live["pid"]
                    result = "The scan timestamp advanced on the same configured service. Command-line overrides left Sync.json unchanged."
            c.ui = ui
            c.press(
                "Ctrl+C",
                "After checking, stop the host in the original shell.",
                lambda s: s.count("Atlas $") >= 3,
            )
            until("host stopped", lambda: not state()["running"])
            assert lab.config("Atlas").read_bytes() == config_before
            c.finish(result, poster=-2)
