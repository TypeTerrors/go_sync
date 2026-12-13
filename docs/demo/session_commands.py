"""Short reference clips for each folder session command."""

from clips import Clip
from command_clips import note, paired
from commands import execute, prompt, shell
from folder_clips import address, check_data, create, finish, matching, session, targets
from peer_lab import Lab, until
from permanent_lab import PermanentLab

LIST = "gosync session list | jq '.sessions[] | {label,id,role,state}'"
PEERS = "gosync session peers | jq '.[] | {name,id,receive_mode}'"
INSPECT = "gosync session inspect \"$sid\" | jq '{label,state,folder,bytes}'"


def session_commands(binary, topic):
    titles = {
        "F46": "List live folder sessions",
        "F47": "Find a folder receiver’s ID",
        "F48": "Add a folder peer by address",
        "F49": "Start a folder transfer from the shell",
        "F50": "Read the participants in a folder session",
        "F51": "Accept an offered folder from the shell",
        "F52": "Request final verification from the shell",
        "F53": "Cancel one folder session by ID",
        "F54": "Resume a canceled folder session by ID",
        "F55": "Stop permanent sync and keep the host",
        "F56": "Start permanent sync on the same host",
        "F57": "Open Transfer Manager from the shell",
        "F58": "Jump straight to the folder wizard",
        "F59": "Open a specific folder transfer by ID",
    }
    if topic in ("F55", "F56"):
        sync_command(binary, topic, titles[topic])
        return
    with Lab(binary) as lab:
        if topic == "F48":
            lab.setup()
            lab.start("Atlas")
            lab.start("Studio")
        else:
            paired(lab, "manual" if topic == "F51" else "automatic")
            until("folder picker populated", lambda: lab.command("Atlas", "session", "peers"))
        source = lab.home("Atlas") / "Clips"
        source.mkdir()
        file = source / "Notes.txt"
        file.write_text("Scene 3\n")
        if topic not in ("F47", "F48", "F49", "F58"):
            sid = create(lab, source)
            if topic != "F51":
                roots = targets(lab, sid, ["Studio"], file)
            else:
                until("offered", lambda: session(lab, "Studio", sid))
            if topic == "F54":
                lab.command("Atlas", "session", "cancel", sid)
                until("stopped", lambda: session(lab, "Studio", sid)["state"] == "interrupted")
                file.write_text("Scene 3, take 5\n")
        pre = {
            "F47": "Folder transfers use their own peer IDs. Use the ID from `session peers` for this tool.",
            "F48": "Both peers belong to one group. Use the actual address and listening port of your paired peer. This loopback address exists only in the example.",
            "F49": "Create a source folder called Clips. Existing files and future changes will be shared with the selected receiver.",
            "F51": "Studio has a pending folder offer in Manual mode. Use a new, empty directory on the receiver.",
            "F52": "Run on the source after closing the external writer.",
            "F53": "This command cancels immediately. Check the session ID first.",
            "F54": "The source changed while the session was canceled. Studio kept its earlier copy.",
        }
        with shell(lab, "Studio" if topic == "F51" else "Atlas") as ui:
            c = Clip(
                binary,
                topic,
                titles[topic],
                ui,
                prerequisite=pre.get(topic, "Start the paired host before attaching to its folder controls."),
            )
            if topic == "F46":
                execute(
                    c,
                    "gosync session list | jq '.device.name'",
                    "Check which host you are inspecting.",
                    '"Atlas"',
                )
                execute(c, LIST, "Read each session’s name, ID, role and state.", sid)
                execute(
                    c,
                    "gosync session list | jq '.sessions[].folder'",
                    "Find the current source or receiving path.",
                    "/Atlas/Clips",
                )
                assert session(lab, "Atlas", sid)["role"] == "send"
                c.finish("The running host reported the active session and the correct source folder.")
            elif topic == "F47":
                peer = lab.command("Atlas", "session", "peers")[0]
                execute(
                    c,
                    "gosync session peers | jq length",
                    "Count known devices that support folder sessions.",
                    "1",
                )
                execute(c, PEERS, "Find Studio’s folder peer ID and incoming policy.", peer["id"])
                execute(
                    c,
                    "gosync session peers | jq '.[] | {name,receive_folder,last_seen}'",
                    "Read the inbox label and last contact time.",
                    "GoSync",
                )
                assert str(lab.home("Studio")) not in ui.text()
                c.finish(
                    "Atlas found the correct folder peer ID for Studio without exposing a private folder path.",
                    poster=1,
                )
            elif topic == "F48":
                execute(c, "gosync session peers", "Begin with no known receiver addresses.", "[]")
                execute(
                    c,
                    "gosync session add-peer " + address(lab, "Studio"),
                    "Connect to the other peer’s listening address.",
                    "Studio",
                )
                execute(c, PEERS, "Check the device ID and receive mode before sending.", "automatic")
                until("download peers", lambda: lab.downloads("Atlas", "list")["peers"])
                execute(
                    c, "gosync downloads list", "The same host also appears in Downloads.", "No downloads yet"
                )
                c.finish("The two tools found Studio. Use each tool’s own ID for its commands.", poster=2)
            elif topic == "F49":
                peer = lab.command("Atlas", "session", "peers")[0]
                execute(c, PEERS, "Find Studio’s folder peer ID.", peer["id"])
                note(c, "peer", peer["id"], "Use the folder peer ID for Studio.")
                execute(
                    c,
                    'gosync session create --source ~/Clips --peer "$peer" --label Clips | jq .id',
                    "Start a one-way transfer. Keep the returned session ID.",
                )
                sid = session(lab, "Atlas")["id"]
                assert sid in ui.text()
                targets(lab, sid, ["Studio"], file)
                execute(c, LIST, "The source keeps watching for future writes.", "watching")
                c.finish("Studio received Notes.txt in a new directory and Atlas kept watching Clips.")
            elif topic in ("F57", "F58", "F59"):
                command = "gosync tui"
                if topic == "F59":
                    execute(c, LIST, "Find the ID of the target session.", sid)
                    note(c, "sid", sid, "Copy its full ID.")
                    command += ' --session "$sid"'
                    shown = sid
                elif topic == "F58":
                    command += " --new"
                    shown = "Choose a source folder"
                else:
                    shown = "Transfer Manager"
                prompt(c, command, "Use the folder manager’s direct entry point.")
                c.press("Enter", "Check the connected peer in the terminal.", shown)
                if topic == "F57":
                    c.press("Enter", "Open the selected temporary session.", sid)
                if topic == "F58":
                    c.press("End", "In this example Clips is the last directory.", "│ Clips/")
                    c.press("Enter", "Open it to check the contents.", "Folder: " + str(source))
                c.press(
                    "Esc", "Return to the manager without stopping the host.", "Temporary folder transfers"
                )
                c.press("q", "Detach and return to your shell.", "Atlas $")
                assert lab.command("Atlas", "peer", "status")["running"]
                c.finish("The manager detached. The same peer remained available.", poster=-3)
            else:
                execute(c, LIST, "Find Clips. Check its state and role.", sid)
                note(c, "sid", sid, "Copy the full session ID.")
                if topic == "F50":
                    execute(c, INSPECT, "Read the current path and tracked bytes.", "/Atlas/Clips")
                    execute(
                        c,
                        "gosync session inspect \"$sid\" | jq '.participants[] | {state,destination}'",
                        "Check the receiver’s state and directory label.",
                        "accepted",
                    )
                    assert roots[0].name in ui.text()
                    c.finish("The participant’s directory label matched the session folder on Studio.")
                elif topic == "F51":
                    execute(c, "mkdir ~/Rushes", "Prepare an empty directory exclusively for Clips.")
                    execute(
                        c,
                        'gosync session accept "$sid" --destination ~/Rushes | jq .folder',
                        "Accept on Studio and check the returned local path.",
                        "/Studio/Rushes",
                    )
                    targets(lab, sid, ["Studio"], file)
                    execute(c, "cat ~/Rushes/Notes.txt", "Read the file received from Atlas.", "Scene 3")
                    c.finish("The offered session started in the selected empty folder on Studio.")
                elif topic == "F52":
                    execute(
                        c,
                        'gosync session finish "$sid"',
                        "Start verification only after the last write.",
                        '"ok": true',
                    )
                    finish(lab, sid, ["Studio"], file, roots)
                    execute(
                        c,
                        "gosync session inspect \"$sid\" | jq '{state,receipt:.participants[].receipt}'",
                        "Check for complete and a receipt from Studio.",
                        "complete",
                    )
                    assert session(lab, "Atlas", sid)["participants"][0]["receipt"] in ui.text()
                    c.finish(
                        "The source and receiver verified the same manifest and Studio returned a receipt."
                    )
                elif topic == "F53":
                    execute(
                        c,
                        'gosync session cancel "$sid"',
                        "Stop watching only the chosen session.",
                        '"ok": true',
                    )
                    until("interrupted", lambda: session(lab, "Studio", sid)["state"] == "interrupted")
                    execute(c, INSPECT, "Check for canceled. The source and earlier copy remain.", "canceled")
                    check_data(file, roots)
                    c.finish("The session stopped and the earlier file remained on both computers.")
                else:
                    execute(
                        c,
                        'gosync session resume "$sid"',
                        "Resume using the same retained session ID.",
                        '"ok": true',
                    )
                    check_data(file, roots)
                    assert session(lab, "Studio", sid)["folder"] == str(roots[0])
                    execute(c, INSPECT, "The source is watching again.", "watching")
                    c.finish("Studio reused its receiving folder and caught up with the source.")


def sync_command(binary, topic, title):
    with PermanentLab(binary) as lab:
        lab.pair()
        start = topic == "F56"
        pid = lab.status()["pid"]
        source = lab.folder("Studio") / "Edit.txt"
        dest = lab.folder("Atlas") / source.name
        if start:
            lab.command("Atlas", "session", "permanent-stop", "--config", "Sync.json")
            source.write_text("New edit\n")
        with shell(lab) as ui:
            c = Clip(
                binary,
                topic,
                title,
                ui,
                prerequisite="Use a running configuration with permanent synchronization, called Sync.json here.",
            )
            check = "gosync session list --config Sync.json | jq '{pid,permanent}'"
            execute(c, check, "Read the running peer’s PID and current sync state.", str(pid))
            action = "start" if start else "stop"
            execute(
                c,
                "gosync session permanent-" + action + " --config Sync.json",
                "Change only the permanent job on this host.",
                '"ok": true',
            )
            assert lab.status()["permanent"]["running"] == start
            execute(c, check, "Verify the state change and compare the PID.")
            if start:
                until("new edit", lambda: matching(dest, source.read_bytes()))
                execute(
                    c, "cat ~/Shared/Edit.txt", "Read the change made on Studio during the pause.", "New edit"
                )
            assert lab.status()["pid"] == pid
            c.finish(
                "Permanent sync is "
                + ("running" if start else "paused")
                + ". The same GoSync peer is still running."
            )
