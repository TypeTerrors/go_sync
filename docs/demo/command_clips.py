"""Shell reference. Execute each action against owned peers and validate its effect."""

from pathlib import Path

from clips import Clip
from commands import execute, prompt, shell
from peer_lab import Lab, MIB, until
from routing_clips import book, receive, release, latest
from transfer_clips import add


def note(c, name, value, caption):
    # Show how to store a copied ID. The guide uses a replaceable example.
    assert value and all(ch.isalnum() or ch in "-_@." for ch in value)
    execute(c, name + "=" + value, caption, label="ID")


def show_jobs(c, wait="Coastline.bin", caption="Match the filename to its full job ID."):
    execute(c, "gosync downloads list", caption, wait)


def paired(lab, mode="automatic"):
    lab.setup()
    a = lab.start("Atlas")
    b = lab.start("Studio", "Atlas", mode=mode)
    until(
        "direct",
        lambda: all(
            any(p["online"] and p.get("destinations") for p in lab.downloads(n, "list")["peers"])
            for n in lab.ports
        ),
    )
    return a["device"]["id"], b["device"]["id"]


def commands(binary, topic):
    n = int(topic[1:])
    if 87 <= n <= 93:
        from tuning_clips import tuning

        tuning(binary, topic)
    elif n == 86:
        from host_clips import find_help

        find_help(binary)
    elif n == 83:
        from destination_commands import locations

        locations(binary, topic)
    elif n >= 84:
        from host_clips import workspace

        workspace(binary,topic)
    elif n >= 69:
        from maintenance_clips import maintenance

        maintenance(binary, topic)
    elif n >= 60:
        from host_clips import host

        host(binary, topic)
    elif n >= 46:
        from session_commands import session_commands

        session_commands(binary, topic)
    elif n >= 36:
        from destination_commands import locations

        locations(binary, topic)
    elif n in (14, 15, 16, 34, 35):
        basics(binary, topic)
    elif n in (30, 31, 32, 33):
        move(binary, topic)
    else:
        control(binary, topic)


def basics(binary, topic):
    titles = {
        "F14": "Search selected providers in the shell",
        "F15": "Add a link with a folder and receiver",
        "F16": "Read job IDs and pause a download",
        "F34": "Choose fields from JSON output",
        "F35": "Open a specific device’s copy by ID",
    }
    with Lab(binary, size=12 * MIB) as lab:
        _, peer = paired(lab)
        lab.feed.limit = 4 * MIB
        if topic in ("F14", "F15"):
            with shell(lab) as ui:
                if topic == "F14":
                    lab.feed.catalog.append("Coastline NSFW Sample")
                    c = Clip(
                        binary,
                        topic,
                        titles[topic],
                        ui,
                        prerequisite="A local Studio Archive feed contains three fictional titles matching coast. One carries an NSFW label.",
                    )
                    execute(
                        c,
                        "gosync downloads search coast",
                        "Search the enabled providers. Compare size and source.",
                        "Coastline After Dark",
                    )
                    assert "http" not in ui.text() and "Coastline NSFW Sample" in ui.text()
                    execute(
                        c,
                        "gosync downloads search coast --sfw",
                        "Hide likely adult listings for this search. Two titles remain.",
                        "Coastline After Dark",
                    )
                    assert ui.text().count("Coastline NSFW Sample") == 1
                    assert ui.text().count("Coastline After Dark") == 2
                    execute(
                        c,
                        'gosync downloads search "spring tide"',
                        "Use quotes to narrow a multiword search.",
                        "Spring Tide",
                    )
                    assert lab.feed.catalog_hits["", "coast"] and lab.feed.catalog_hits["", "spring tide"]
                    execute(
                        c,
                        "gosync downloads search coast --sfw=false",
                        "Show every match for this search, even on an SFW profile.",
                        "Coastline NSFW Sample",
                    )
                    assert "http" not in ui.text() and len(lab.downloads("Atlas", "search", "coast")) == 3
                    c.finish("Both overrides last for one command. The saved setting stays the same.")
                    return
                c = Clip(
                    binary,
                    topic,
                    titles[topic],
                    ui,
                    prerequisite="Use a trusted file URL and a paired receiver. The example address exists only in this local lab.",
                )
                show_jobs(c, "Studio", "Find Studio’s device ID in the peer list.")
                note(c, "peer", peer, "Copy the entire ID of the intended receiver.")
                execute(c, "mkdir ~/Exports", "Prepare a local folder for Atlas.")
                execute(
                    c, "url=" + lab.feed.url("Coastline"), "Use the URL of a file you can download.", label="URL"
                )
                execute(
                    c,
                    'gosync downloads add "$url" --folder ~/Exports --peer "$peer"',
                    "Queue the file and save the returned job ID.",
                    '"action":"add"',
                )
                job = latest(lab)
                receive(lab, job)
                show_jobs(c, "Exports", "Check the source’s Save to line.")
                release(lab, job)
                assert Path(lab.job("Atlas", job)["path"]).parent.name == "Exports"
                assert lab.job("Atlas", job)["targets"] == [peer]
                assert Path(lab.job("Studio", job)["path"]).parent.name == "GoSync"
                show_jobs(c, "complete", "Atlas used Exports. Studio kept its own inbox.")
                c.finish(
                    "The source saved this file in Exports and mirrored it only to the selected device.", poster=4
                )
            return
        job = add(lab, "Coastline")
        receive(lab, job)
        with shell(lab) as ui:
            c = Clip(
                binary,
                topic,
                titles[topic],
                ui,
                prerequisite="Start with Coastline downloading on Atlas and Studio receiving a copy.",
            )
            if topic == "F34":
                execute(
                    c,
                    "gosync peer status --json | jq '{pid,owner,running}'",
                    "Check the host using only three fields.",
                    '"running": true',
                )
                execute(
                    c,
                    "gosync downloads list | jq '.jobs[] | {name,state}'",
                    "A pipe automatically selects JSON.",
                    '"state"',
                )
                release(lab, job)
                execute(
                    c,
                    "gosync downloads list --json | jq '.jobs[] | {name,state,total}'",
                    "Add the final size in bytes.",
                    "complete",
                )
                assert "http" not in ui.text() and "12582912" in ui.text()
                c.finish("The script read live host and download states without exposing file URLs.")
                return
            show_jobs(c)
            note(c, "job", job, "Copy the complete ID of the download you want to inspect.")
            if topic == "F16":
                execute(c, 'gosync downloads pause "$job"', "Pause only this local job.", '"action":"pause"')
                show_jobs(c, "paused", "Check the new state beside the original name.")
                assert lab.job("Atlas", job, "paused")
                c.finish("The listed download paused with its verified bytes intact.")
            else:
                note(c, "peer", peer, "Copy the device ID of the receiving peer.")
                prompt(
                    c,
                    'gosync downloads --job "$job" --device "$peer"',
                    "Select a job and a specific device together.",
                )
                c.press("Enter", "Open the exact receiver in Transfers.", "Studio   ←   Atlas")
                c.press("Enter", "Inspect the selected copy’s verified chunk range.", "Chunks")
                release(lab, job)
                c.show("Ready", "The viewed copy has finished verification.", "All copies ready")
                c.finish("The terminal opened Studio’s progress directly for the chosen job.", poster=4)


def control(binary, topic):
    action = {
        "F23": "pause",
        "F24": "resume",
        "F25": "retry",
        "F26": "cancel",
        "F27": "forget",
        "F28": "accept",
        "F29": "accept",
    }[topic]
    titles = {
        "F23": "Pause one download from the shell",
        "F24": "Resume a paused job from the shell",
        "F25": "Retry a restored download destination",
        "F26": "Cancel one local copy by ID",
        "F27": "Forget a completed job by ID",
        "F28": "Accept a manual download in the inbox",
        "F29": "Accept a download in a local folder",
    }
    with Lab(binary, size=12 * MIB) as lab:
        manual = action == "accept"
        paired(lab, "manual" if manual else "automatic")
        lab.feed.limit = 4 * MIB
        folder = lab.home("Atlas") / "Archive" if topic == "F25" else None
        if folder:
            folder.mkdir()
        job = add(lab, "Coastline", folder=folder)
        who = "Studio" if manual or action == "cancel" else "Atlas"
        if manual:
            until("offer", lambda: lab.job(who, job, "offered"))
        else:
            receive(lab, job)
        if action == "resume":
            lab.downloads(who, "pause", job)
        elif action == "forget":
            release(lab, job)
            published = Path(lab.job(who, job)["path"])
        elif action == "retry":
            hidden = folder.rename(folder.with_name("Disconnected"))
            lab.feed.limit = lab.feed.size
            until("storage error", lambda: lab.job(who, job, "needs folder"))
        elif action == "pause":
            second = add(lab, "River")
            receive(lab, second)
        instructions = {
            "F25": "The same Archive directory will be reconnected before retrying.",
            "F26": "On Studio only, cancel a disposable incoming copy. This command removes its partial data immediately.",
            "F27": "Forgetting a finished job immediately stops sharing it here. Keep the file’s path for comparison.",
            "F28": "The receiving peer is set to Manual.",
            "F29": "The receiving peer is set to Manual. Use a folder you own on this device.",
        }
        with shell(lab, who) as ui:
            c = Clip(
                binary,
                topic,
                titles[topic],
                ui,
                prerequisite=instructions.get(topic, "Use a running GoSync peer with this download in the list."),
            )
            show_jobs(c)
            note(c, "job", job, "Use the full ID shown below Coastline.")
            if action == "retry":
                hidden.rename(folder)
                execute(c, "ls -d ~/Archive", "Reconnect the same storage and check the path.", "/Atlas/Archive")
            if topic == "F29":
                execute(c, "mkdir ~/Archive", "Create a local destination for this incoming file.")
            cmd = "gosync downloads " + action + ' "$job"' + (" --folder ~/Archive" if topic == "F29" else "")
            captions = {
                "pause": "Pause the selected copy only.",
                "resume": "Continue the paused job with its saved data.",
                "cancel": "Cancel this partial copy. The sender keeps its own file.",
                "forget": "Remove this history entry and stop serving this file.",
                "retry": "Retry after the original destination is available again.",
                "accept": "Accept this specific offer on Studio.",
            }
            execute(c, cmd, captions[action], '"action":"' + action + '"')
            if action == "pause":
                release(lab, second)
                assert lab.job(who, job, "paused")
                show_jobs(c, "paused", "River finished while Coastline stayed paused.")
                c.finish("Only Coastline paused. The second job finished on both devices.")
            elif action == "cancel":
                release(lab, job, "Atlas")
                assert lab.job(who, job, "canceled") and not list(lab.home(who).rglob("Coastline.bin"))
                show_jobs(c, "canceled", "Check the canceled state on this device.")
                c.finish("The sender completed its file. Studio published no partial content.")
            elif action == "forget":
                assert not lab.job(who, job) and published.is_file()
                show_jobs(c, "No downloads yet", "The local entry is gone.")
                execute(
                    c, "ls -lh ~/Downloads/GoSync/Coastline.bin", "The finished file is still in the inbox.", "12M"
                )
                c.finish("The local job is no longer shared. Its file remains available on disk.", poster=3)
            else:
                release(lab, job)
                expected = "Archive" if topic in ("F29", "F25") else "GoSync"
                assert Path(lab.job(who, job)["path"]).parent.name == expected
                show_jobs(c, "complete", "Check the same ID and its published path.")
                c.finish("The job finished on both peers and the verified local file is in " + expected + ".")


def remote_ref(c, peer, d):
    note(c, "peer", peer, "Use Studio’s device ID from the peer list.")
    execute(
        c, 'gosync destinations list --peer "$peer"', "Read the approved labels and current revision.", "Media"
    )
    ref = d["id"] + "@" + str(d["revision"])
    note(c, "ref", ref, "Combine Media’s destination ID and revision as ID@REVISION.")


def move(binary, topic):
    names = {
        "F30": "Move an active local download",
        "F31": "Confirm a finished move from the shell",
        "F32": "Redirect an active receiver by ID",
        "F33": "Set a destination when adding a download",
    }
    with Lab(binary, size=12 * MIB) as lab:
        sender, receiver = paired(lab)
        lab.feed.limit = 4 * MIB
        remote = topic in ("F32", "F33")
        archive = lab.home("Studio") / "Archive"
        if remote:
            d = book(lab, "add", "Media", archive, "--sender", sender)["entries"][0]
        if topic != "F33":
            job = add(lab, "Coastline")
            receive(lab, job)
        if topic == "F31":
            release(lab, job)
            old = Path(lab.job("Studio", job)["path"])
        with shell(lab, "Atlas" if remote else "Studio") as ui:
            c = Clip(
                binary,
                topic,
                names[topic],
                ui,
                prerequisite="Studio has shared Media with Atlas. Supply your own trusted URL when adding a job."
                if remote
                else "Run these commands on Studio, which owns the copy you want to move.",
            )
            show_jobs(c, "Studio", "Check the receiver ID and any active jobs on this peer.")
            if topic != "F33":
                note(c, "job", job, "Copy the job ID from Coastline.bin.")
            if remote:
                remote_ref(c, receiver, d)
                if topic == "F32":
                    execute(
                        c,
                        'gosync downloads move "$job" --destination "$peer=$ref"',
                        "Ask Studio to use Media for this active copy.",
                        '"action":"move"',
                    )
                else:
                    execute(
                        c,
                        "url=" + lab.feed.url("Coastline"),
                        "For this example, set the URL of the lab download.",
                        label="URL",
                    )
                    execute(
                        c,
                        'gosync downloads add "$url" --destination "$peer=$ref"',
                        "Reserve Media for Studio before starting the file.",
                        '"action":"add"',
                    )
                    job = latest(lab)
                    receive(lab, job)
                assert str(archive) not in ui.text() and not list(archive.iterdir())
                assert Path(lab.job("Studio", job)["staging_folder"]).name == "GoSync"
                release(lab, job)
                with shell(lab, "Studio") as other:
                    c.ui = other
                    show_jobs(c, "/Archive/Coastline.bin", "Check the final path locally on Studio.")
                assert sum(lab.feed.hits.values()) == 1
                c.finish(
                    "The receiver published a verified file in its private Archive directory, which it calls Media.",
                    poster=-2,
                )
            else:
                execute(c, "mkdir ~/Archive", "Prepare an empty directory.")
                cmd = 'gosync downloads move "$job" --folder ~/Archive'
                if topic == "F31":
                    execute(
                        c,
                        cmd,
                        "A published copy requires confirmation on this computer.",
                        "confirm the move on this device",
                        success=False,
                        ms=2800,
                    )
                    assert old.exists() and not list(archive.iterdir())
                    execute(
                        c, cmd + " --confirm", "After checking the paths, confirm this move.", '"action":"move"'
                    )
                    until("moved", lambda: (archive / old.name).exists() and not old.exists())
                else:
                    execute(c, cmd, "Select the final folder before verification.", '"action":"move"')
                    assert not list(archive.iterdir())
                    show_jobs(c, "/Archive", "The pending location appears beside Save to.")
                release(lab, job)
                show_jobs(c, "/Archive/Coastline.bin", "Check the published file in Archive.")
                c.finish(
                    "The receiver moved its own verified file into Archive. The source stayed unchanged.",
                    poster=-2,
                )
            assert Path(lab.job("Studio", job)["path"]) == archive / "Coastline.bin"
