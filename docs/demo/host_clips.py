"""Host selection and lifecycle with real foreground and detached processes."""

from clips import Clip
from commands import execute, shell
from peer_lab import Lab, until
from permanent_lab import PermanentLab

TITLES = {
    "F60": "Attach to the existing peer from the shell",
    "F61": "Select a downloads profile",
    "F62": "Select a permanent workspace",
    "F63": "Start a standalone downloads host",
    "F64": "Stop an idle standalone host",
    "F65": "Import a private invitation from the shell",
    "F66": "Start a local-only peer from the shell",
    "F67": "Create a group in the background",
    "F68": "Check the installed build and find peer help",
}
STATUS = "gosync peer status"


def host(binary, topic):
    if topic == "F62":
        with PermanentLab(binary) as lab:
            lab.pair()
            pid = lab.status()["pid"]
            with shell(lab) as ui:
                c = Clip(
                    binary,
                    topic,
                    TITLES[topic],
                    ui,
                    prerequisite="The folder service in this example is already running with Sync.json. Use a configuration you initialized on this device.",
                )
                execute(
                    c,
                    "gosync config --config Sync.json | jq '{folder,folder_id,state_dir}'",
                    "Check the workspace and state paths before selecting it.",
                    "/Atlas/Shared",
                )
                execute(
                    c,
                    "gosync peer select --config Sync.json",
                    "Remember this configuration on this account.",
                    "/Atlas/Sync.json",
                )
                execute(c, STATUS, "Check the file, PID and permanent sync state.", str(pid))
                status = lab.command("Atlas", "peer", "status")
                assert (
                    status["pid"] == pid
                    and status["permanent"]["running"]
                    and status["config"] == str(lab.config("Atlas"))
                )
                c.finish(
                    "The selected peer points to the existing workspace. Later commands can omit the configuration path."
                )
        return
    with Lab(binary) as lab:
        lab.setup(["Atlas"] if topic in ("F65", "F66", "F67", "F68") else ["Atlas", "Studio"])

        def status(who="Atlas"):
            return lab.command(who, "peer", "status")

        if topic == "F60":
            lab.start("Atlas")
            pid = status()["pid"]
        if topic == "F64":
            lab.start("Atlas")
        if topic == "F65":
            lab.home("Studio").mkdir()
            lab.ports["Studio"] = 0
            invitation = lab.home("Studio") / "Invitation"
            lab.run("Atlas", "downloads", "invite", "--name", "Studio", "--out", invitation)
            issuer = lab.command("Atlas", "--mode=background", "--name", "Atlas")
        prerequisites = {
            "F60": "An existing host is running. `peer attach` can also start a stopped host. Use `peer status` for a read-only check.",
            "F61": "Use a profile that is already initialized. The example shows the default Linux profile.",
            "F63": "The downloads profile has already been paired on this account.",
            "F64": "Use this command for the standalone host only. Wait for pending transfers to finish before stopping it.",
            "F65": "On a new device, receive a unique Invitation directory over a private channel. Confirm the issuing group independently. Never display, reuse or post the key.",
            "F66": "Use a fresh profile for this example. Local-only mode keeps this peer off the mirroring network.",
            "F67": "Use a fresh profile on the first device. Additional devices should join this group with individual invitations.",
            "F68": "Run the installed CLI. The revision varies with the build.",
        }
        with shell(lab, "Studio" if topic == "F65" else "Atlas") as ui:
            c = Clip(binary, topic, TITLES[topic], ui, prerequisite=prerequisites[topic])
            if topic == "F60":
                execute(c, STATUS, "Note the owner and process ID on the first line.", f"PID {pid}")
                execute(
                    c,
                    "gosync peer attach",
                    "Check that the same host answered.",
                    lambda s: s.count(f"PID {pid}") == 2,
                )
                execute(
                    c,
                    STATUS + " --json | jq '{pid,owner,running}'",
                    "A script can read the same fields in JSON.",
                    '"running": true',
                )
                assert status()["pid"] == pid
                c.finish("Attach returned the original PID. No second peer was started.")
            elif topic == "F61":
                execute(
                    c,
                    "gosync peer select --profile ~/.config/gosync/cascade",
                    "Select the directory containing the existing identity.",
                    '{"profile":',
                )
                execute(c, STATUS, "The profile is selected even while stopped.", "Stopped")
                assert not status()["running"] and status()["profile"] == str(lab.profile("Atlas"))
                execute(
                    c,
                    "gosync peer attach",
                    "Attach starts the selected peer. Check the profile path.",
                    "Running  ·  PID",
                )
                assert status()["running"] and status()["profile"] == str(lab.profile("Atlas"))
                c.finish("The profile stayed selected across commands. Attach started that peer.")
            elif topic == "F63":
                execute(c, STATUS, "Confirm the selected host is stopped.", "Stopped")
                execute(
                    c,
                    "gosync downloads start --name Atlas",
                    "Start the host and check the inbox.",
                    "No downloads yet.",
                )
                execute(c, STATUS, "Check the device, process owner and receiving policy.", "detached")
                info = status()
                assert info["owner"] == "detached" and info["downloads"]["device"]["name"] == "Atlas"
                c.finish("The detached downloads host is running without an open terminal interface.")
            elif topic == "F64":
                execute(c, STATUS, "Check the owner, active jobs and pending folder offers.", "detached")
                assert not status()["active_transfers"] and not status()["downloads"]["active"]
                execute(c, "gosync downloads stop", "Stop the idle standalone host.", '"action":"stop"')
                until("stopped", lambda: not status()["running"])
                execute(c, STATUS, "Confirm the selected peer is stopped.", "Stopped")
                c.finish("The standalone peer stopped. Its saved profile is still available.")
            elif topic == "F65":
                execute(
                    c,
                    "gosync downloads join --identity ./Invitation",
                    "Import only this device’s private invitation.",
                    "Enrolled.",
                )
                assert not status("Studio")["running"]
                execute(
                    c,
                    "gosync peer start --name Studio",
                    "Start the newly enrolled device.",
                    "Running  ·  PID",
                )
                until(
                    "paired device online",
                    lambda: any(
                        p["online"] and p["name"] == "Atlas" for p in lab.downloads("Studio", "list")["peers"]
                    ),
                )
                execute(
                    c,
                    STATUS + " --json | jq '{group,discovery}'",
                    "Compare the group ID with Atlas over a trusted channel.",
                    issuer["group"],
                )
                joined = status("Studio")
                assert (
                    joined["group"] == issuer["group"]
                    and joined["downloads"]["device"]["id"] != issuer["downloads"]["device"]["id"]
                )
                execute(c, "gosync downloads list", "Confirm that Atlas is online.", "Atlas")
                c.finish(
                    "Studio joined the original group with its own identity. Remove extra transport copies of the invitation."
                )
            elif topic in ("F66", "F67"):
                local = topic == "F66"
                execute(c, STATUS, "Begin with a fresh, stopped profile.", "Stopped")
                execute(
                    c,
                    "gosync --mode=background --name Atlas" + (" --local-only" if local else " --invite-only"),
                    "Check Network and Receiving on the new peer.",
                    "Local only" if local else "mDNS discovery",
                )
                info = status()
                assert info["running"] and info["local_only"] == local and info["discovery"] != local
                assert info["transfer_mode"] == ("off" if local else "automatic")
                if local:
                    execute(
                        c,
                        STATUS + " --json | jq '{local_only,discovery,transfer_mode}'",
                        "Local only is on. Discovery and incoming transfers are off.",
                        '"local_only": true',
                    )
                    assert not lab.downloads("Atlas", "list")["peers"]
                    c.finish(
                        "This device can download independently. It does not advertise or accept mirrors."
                    )
                else:
                    execute(
                        c,
                        STATUS + " --json | jq '{group,discovery}'",
                        "Find the group ID to compare with invited devices.",
                        info["group"],
                    )
                    assert info["group"]
                    c.finish(
                        "Atlas created a new trust group. Use downloads invite on this device to add another peer."
                    )
            elif topic == "F68":
                execute(c, "gosync --version", "Read the build ID and full Git revision.", "commit ")
                execute(
                    c,
                    "gosync peer --help",
                    "Find launch modes, status and peer selection.",
                    "gosync peer select",
                )
                assert not status()["running"]
                c.finish("Both commands returned without starting a peer.")
            else:
                raise ValueError(topic)


def workspace(binary, topic):
    from commands import prompt

    with PermanentLab(binary) as lab:
        if topic == "F84":
            lab.prepare()
            lab.reservations.pop("Atlas").close()
            with shell(lab) as ui:
                c = Clip(
                    binary,
                    topic,
                    "Run a configured folder peer in the foreground",
                    ui,
                    prerequisite="Start with a stopped, initialized workspace. Use a second shell in the same directory for inspection. The first shell owns the foreground process.",
                )
                execute(
                    c,
                    "gosync peer status --config Sync.json",
                    "Check that this workspace is stopped.",
                    "Stopped",
                )
                prompt(c, "gosync --config Sync.json", "Run the service in the current shell.")
                c.press("Enter", "Wait for the listening port and folder name.", "permanent folder=Studio")
                pid = until("foreground service", lambda: lab.status().get("pid"))
                with shell(lab) as other:
                    c.ui = other
                    execute(
                        c,
                        "gosync peer status --config Sync.json",
                        "In another shell, check the PID and permanent sync state.",
                        str(pid),
                    )
                    assert lab.status()["permanent"]["running"] and lab.status()["owner"] == "daemon"
                c.ui = ui
                c.press(
                    "Ctrl+C",
                    "When done, stop this foreground service in its original shell.",
                    lambda s: s.count("Atlas $") >= 3,
                )
                until("foreground stopped", lambda: not lab.status()["running"])
                execute(
                    c,
                    "gosync peer status --config Sync.json",
                    "Check that this workspace stopped cleanly.",
                    lambda s: s.count("Stopped") == 2,
                )
                c.finish(
                    "The command ran the selected workspace until interrupted. Its saved configuration and history remain.",
                    poster=3,
                )
        elif topic == "F85":
            lab.pair()
            with shell(lab) as ui:
                c = Clip(
                    binary,
                    topic,
                    "Attach through the peer’s private state path",
                    ui,
                    prerequisite="Use the existing state directory of a running peer on your own account. Avoid sharing state between separate services.",
                )
                pid = lab.status()["pid"]
                execute(
                    c,
                    "gosync peer status --config Sync.json",
                    "Identify the original process by its configuration.",
                    str(pid),
                )
                execute(
                    c,
                    "gosync peer attach --state-dir State",
                    "Point to its state directory and compare the process ID.",
                    lambda s: s.count("PID " + str(pid)) == 2,
                )
                prompt(c, "gosync --mode=terminal --state-dir State", "Open the terminal on that same peer.")
                c.press("Enter", "The running peer supplies its live transfer view.", "Search or paste")
                c.press("F2", "Open the menu to find Settings.", "Folder Transfers")
                c.press("4", "Open Settings on the attached peer.", "› Receiving")
                c.press("↑ × 2", "Highlight Connection details.", "› Connection details", input="\x1b[A"*2)
                c.press("Enter", "Confirm the same process ID in Connection details.", "PID " + str(pid))
                assert lab.status()["pid"] == pid
                c.finish(
                    "All three entry points reached the same peer and the same permanent sync service.",
                    poster=1,
                )
        else:
            raise ValueError(topic)


def find_help(binary):
    with Lab(binary) as lab:
        lab.setup(["Atlas"])
        with shell(lab) as ui:
            c = Clip(binary, "F86", "Find commands for folders and trust", ui)
            execute(
                c,
                "gosync session --help",
                "Read what each command expects before choosing an ID.",
                "session create",
            )
            execute(
                c,
                "gosync trust --help",
                "Review the two trust operations. Keep credentials private.",
                "trust issue",
            )
            execute(c, "gosync peer status", "Check that reading help left the host stopped.", "Stopped")
            assert not lab.command("Atlas", "peer", "status")["running"]
            assert not (lab.profile("Atlas") / "group").exists()
            c.finish(
                "Both commands displayed help without creating an identity, starting a peer or changing files.",
                poster=1,
            )
