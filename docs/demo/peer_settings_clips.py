"""Native terminal and shell recordings in disposable private invitation groups."""

import os
from pathlib import Path

from clips import Clip
from commands import execute, shell
from peer_lab import MIB, Lab, until
from peer_settings import linked
from routing_clips import keys, latest, release
from selected_receivers import online


def settings(binary, topic):
    if os.getenv("GOSYNC_PRIVATE_LAN") != "1" or os.uname().nodename != "Atlas":
        raise RuntimeError("Use docs/demo/isolated.sh")
    routing = topic in ("D43", "D44")
    with Lab(binary, size=12 * MIB) as lab:
        lab.setup(["Atlas", "Mini", "Studio"] + (["Workshop"] if routing else []))
        aid = lab.start("Atlas")["device"]["id"]
        rid = lab.start("Mini", "Atlas")["device"]["id"]
        linked(lab, "Atlas", rid)
        if routing:
            return route(lab, topic, aid, rid)
        sid = lab.start("Studio", "Mini")["device"]["id"]
        linked(lab, "Studio", rid)
        approved = lab.home("Mini") / "Videos"
        dest = lab.command(
            "Mini", "destinations", "add", "Series", approved, "--sender", aid
        )["entries"][0]["id"]
        folder = lab.home("Mini") / "Work"
        folder.mkdir()
        if topic in ("D45", "D46"):
            return owner(lab, topic, aid, sid, dest)
        if topic == "D48":
            inbox = lab.command("Mini", "peer", "admin", "inbox-add", "Work", folder)[
                "inboxes"
            ][0]["id"]
            permissions = ["--inbox", inbox]
        elif topic == "D49":
            permissions = ["--rename", dest]
        elif topic == "D50":
            permissions = ["--access", dest + "=" + sid]
        else:
            permissions = ["--mode"]
        lab.command("Mini", "peer", "admin", "grant", aid, *permissions)
        edit(lab, topic, rid, sid, folder)


def route(lab, topic, aid, rid):
    folders = topic == "D44"
    ids = {"Mini": rid, "Studio": lab.start("Studio", "Atlas")["device"]["id"]}
    lab.start("Workshop", "Atlas")
    online(lab, [*ids, "Workshop"])
    chosen = {"Mini": "Movies", "Studio": "Series"}
    if folders:
        for name in ids:
            for label in chosen.values():
                lab.command(
                    name,
                    "destinations",
                    "add",
                    label,
                    lab.home(name) / label,
                    "--sender",
                    aid,
                )
    lab.feed.limit = 4 * MIB
    with lab.terminal("Atlas", "--mode=terminal") as ui:
        ui.wait("Search or paste")
        keys(ui, "coast", "Enter")
        ui.wait("Coastline After Dark")
        if folders:
            keys(ui, "u", "↓", "Space", "↓", "Space", "↑")
            c = Clip(
                lab.binary,
                topic,
                "Review a different folder on each receiver",
                ui,
                prerequisite="Start with Mini and Studio selected in **u**. Both have approved Movies and Series for this origin. Highlight Mini.",
            )
            c.show(
                "Start",
                "Space selects receivers. Use → to choose a folder for Mini.",
                "All eligible devices",
            )
            c.press("→", "Inspect the locations Mini offers to this device.", "Series")
            c.press("↓", "Choose Movies on Mini.")
            c.press(
                "Enter",
                "Keep this choice for the next download.",
                "All eligible devices",
            )
            c.press(
                "↓", "Highlight Studio. Both devices are still selected.", ids["Studio"]
            )
            c.press("→", "These labels now refer to Studio’s own folders.", "Series")
            c.press("↓ × 2", "Choose Series on Studio.", input="\x1b[B" * 2)
            c.press(
                "Enter",
                "Keep Studio’s choice and return to the receiver list.",
                "All eligible devices",
            )
        else:
            c = Clip(
                lab.binary,
                topic,
                "Choose two receivers for one download",
                ui,
                prerequisite="Highlight one search result. Mini, Studio and Workshop are online and accept copies.",
            )
            c.press(
                "u",
                "Automatic delivery includes every eligible receiver.",
                "All eligible devices",
            )
            c.press("↓", "Highlight Mini.", ids["Mini"])
            c.press(
                "Space",
                "Select only Mini. Studio and Workshop are now unchecked.",
                "[ ]  Studio",
            )
            c.press("↓", "Highlight Studio.", ids["Studio"])
            c.press("Space", "Add Studio. Leave Workshop unchecked.", "[ ]  Workshop")
        c.press(
            "Enter", "Save these choices for the next submission.", "Receivers saved"
        )
        c.press(
            "d",
            "Check each receiver and its own destination before starting.",
            "Selected devices only",
        )
        for name, fingerprint in ids.items():
            label = chosen[name] if folders else "Default inbox"
            assert any(
                name in row and fingerprint[:6] in row and "→ " + label in row
                for row in ui.text().splitlines()
            ), ui.text()
        assert not lab.feed.hits
        c.press("Enter", "Start a single download for both devices.", "Coastline.bin")
        jid = latest(lab)
        release(lab, jid, "Atlas", *ids)
        until(
            "two signed receipts",
            lambda: (
                set(lab.job("Atlas", jid)["delivery"].get("holders", []))
                == set(ids.values())
            ),
        )
        assert not lab.job("Workshop", jid)
        for name in ids:
            final = Path(lab.job(name, jid)["path"])
            assert final.parent == (
                lab.home(name) / chosen[name]
                if folders
                else lab.home(name) / "Downloads" / "GoSync"
            )
        if folders:
            c.finish(
                "Mini received its file in Movies. Studio received its file in Series. Both sent signed confirmations and both files matched the original. Workshop got nothing.",
                poster=-2,
            )
        else:
            c.press(
                "3",
                "Check both verified copies in the transfer tree.",
                "All copies ready",
            )
            c.finish(
                "Mini and Studio each used their own default inbox and confirmed their copies. Workshop did not receive a job. Press **u** before a new download to select again.",
                poster=-3,
            )


def owner(lab, topic, aid, sid, dest):
    with shell(lab, "Mini", ADMIN=aid, SENDER=sid, DEST=dest) as ui:
        if topic == "D45":
            c = Clip(
                lab.binary,
                topic,
                "Grant and revoke access to peer settings",
                ui,
                prerequisite="Run these commands on the private receiver, Mini. Verify Atlas’s full device ID on both screens before assigning it to `ADMIN`.",
            )
            execute(
                c,
                "gosync peer admin list",
                "Check local grants. Sending permission alone grants no control.",
                "No administrators",
            )
            execute(
                c,
                'gosync peer admin grant "$ADMIN" --read-only',
                "Let Atlas read the receiving mode.",
                "read mode",
            )
            execute(
                c,
                'gosync peer admin grant "$ADMIN" --mode',
                "Replace that grant so Atlas can change the mode.",
                "read and change mode",
                ms=3000,
            )
            execute(
                c,
                'gosync peer admin revoke "$ADMIN"',
                "Remove Atlas’s access to these settings.",
            )
            execute(
                c, "gosync peer admin list", "Check that Mini has no administrators."
            )
            assert not lab.command("Mini", "peer", "admin", "list")["grants"]
            c.finish(
                "Revoking a grant leaves previous settings, existing copies and independent send permissions in place.",
                poster=2,
            )
            return
        c = Clip(
            lab.binary,
            topic,
            "Limit inboxes and folder permissions",
            ui,
            prerequisite="On Mini, verify the full IDs of the admin (`ADMIN`), another sender (`SENDER`) and a destination (`DEST` from `gosync destinations list`). This example uses `jq`, a single approved inbox and an existing Work folder.",
        )
        execute(
            c,
            'gosync peer admin inbox-add Work "$HOME/Work"',
            "Approve an existing local folder under the label Work.",
            "Approved inbox choices",
            ms=3100,
        )
        execute(
            c,
            "BOX=$(gosync peer admin list --json | jq -r '.inboxes[0].id')",
            "Keep the ID of the only approved inbox in this example.",
            ms=2900,
        )
        execute(
            c,
            'gosync peer admin grant "$ADMIN" --inbox "$BOX" --rename "$DEST" --access "$DEST=$SENDER"',
            "Allow one inbox, one rename and one sender–folder pair.",
            "Select inbox",
            ms=4100,
        )
        execute(
            c,
            'gosync peer admin revoke "$ADMIN"',
            "Remove the grant before retiring the inbox.",
        )
        execute(
            c,
            'gosync peer admin inbox-remove "$BOX"',
            "Withdraw the inbox choice. Work and its contents stay in place.",
        )
        current = lab.command("Mini", "peer", "admin", "list")
        assert (
            not current["grants"]
            and not current["inboxes"]
            and (lab.home("Mini") / "Work").is_dir()
        )
        c.finish(
            "The administrator could only choose the local option and change the approved label or sender pair. The directory stayed on Mini.",
            poster=2,
        )


def edit(lab, topic, rid, sid, folder):
    title, scope = {
        "D47": ("Change receiving mode on a peer", "a mode grant"),
        "D48": (
            "Select a receiver-approved inbox",
            "permission to choose the Work inbox",
        ),
        "D49": ("Rename a destination label remotely", "permission to rename Series"),
        "D50": (
            "Allow and revoke one sender on a receiver",
            "permission to change Studio’s access to Series",
        ),
        "D51": ("Refresh a stale peer settings draft", "a mode grant"),
    }[topic]

    def book():
        return lab.command("Mini", "destinations", "list")

    with lab.terminal("Atlas", "--mode=terminal") as ui:
        ui.wait("Search or paste")
        c = Clip(
            lab.binary,
            topic,
            title,
            ui,
            prerequisite=f"Mini gave Atlas {scope}. Both are connected directly in a private group. Open the terminal on Atlas.",
        )
        c.press(
            "Ctrl+P",
            "Open Peers. Check the highlighted receiver’s full ID.",
            "s Settings",
        )
        assert rid in ui.text()
        c.press(
            "s", "Open the settings Mini permits this device to see.", "Receiving mode"
        )
        if topic in ("D47", "D51"):
            c.press("Enter", "See how Mini handles new offers.", "Accept new copies")
            c.press("↓", "Choose manual approval on Mini.", "Ask on the receiver")
            c.press(
                "Enter",
                "Review the new mode. Nothing has changed yet.",
                "Review change",
            )
            if topic == "D51":
                lab.command("Mini", "destinations", "mode", "off")
                c.press(
                    "a",
                    "Mini’s owner changed the mode first. This draft is stale.",
                    "settings changed",
                    ms=2600,
                )
                assert book()["device"]["mode"] == "off"
                c.press("r", "Fetch the latest mode from Mini.", "Receiving mode")
                c.press(
                    "Enter",
                    "Check why new offers are being skipped.",
                    "Skip new offers",
                )
                c.press(
                    "↓",
                    "Choose automatic receiving for future offers.",
                    "Accept new copies",
                )
                c.press(
                    "Enter",
                    "Check the new draft against the current mode.",
                    "Review change",
                )
                c.press("a", "Apply and wait for Mini to confirm.", "Applied on Mini")
                assert book()["device"]["mode"] == "automatic"
                c.finish(
                    "The stale draft never changed Mini. Refresh and review again after a rejection. If the connection drops during Apply, refresh before deciding whether to retry.",
                    poster=5,
                )
            else:
                c.press(
                    "a",
                    "Apply and wait for Mini to confirm the change.",
                    "Applied on Mini",
                )
                assert book()["device"]["mode"] == "manual"
                c.press("Esc", "Return to Peers.", "s Settings")
                c.finish(
                    "Mini now asks before accepting new copies. Off skips future offers and still lets authorized devices reach these settings.",
                    poster=4,
                )
        elif topic == "D48":
            c.press(
                "↓", "Highlight Default inbox. The mode is read only.", "approved inbox"
            )
            c.press("Enter", "Choose Work from the labels approved on Mini.", "Work")
            c.press(
                "Enter",
                "Review where future downloads and copies will go.",
                "Review change",
            )
            assert (
                str(folder) not in ui.text()
                and str(folder) != book()["default"]["path"]
            )
            c.press("a", "Make Work the default on Mini.", "Applied on Mini")
            assert str(folder) == book()["default"]["path"]
            c.finish(
                "Mini checked the local directory and confirmed the choice. Existing files and transfers stayed in place. Atlas received only a label.",
                poster=-2,
            )
        elif topic == "D49":
            c.press("↓", "Highlight Series on Mini.", "Change the label")
            c.press("Enter", "Open the label editor.", "New destination label")
            c.press("Ctrl+U", "Clear the current label.")
            c.paste("Archive", "Enter the new label senders will see.")
            c.press("Enter", "Compare the two names before applying.", "Review change")
            c.press("a", "Save the label on Mini.", "Applied on Mini")
            entry = book()["entries"][0]
            assert (
                entry["label"] == "Archive"
                and Path(entry["path"]) == lab.home("Mini") / "Videos"
            )
            c.finish(
                "The label changed to Archive. The underlying folder stayed in place. Senders with an old choice may need to select it again.",
                poster=-2,
            )
        else:
            c.press("↓", "Check Studio’s full sender ID for Series.", sid)
            c.press(
                "Enter", "Review the change from Blocked to Allowed.", "Review change"
            )
            c.press(
                "a", "Give Studio permission to deliver to Series.", "Applied on Mini"
            )
            assert sid in book()["entries"][0]["senders"]
            c.press(
                "Enter",
                "Review the same sender and destination before revoking.",
                "Review change",
            )
            c.press(
                "a", "Remove Studio’s access to this destination.", "Applied on Mini"
            )
            assert sid not in book()["entries"][0]["senders"]
            c.finish(
                "Only Studio’s access to Series changed. Studio received no administrative rights. Existing copies stayed on Mini.",
                poster=3,
            )
