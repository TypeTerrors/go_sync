"""Command reference for the receiver's book and source preferences."""

from pathlib import Path
from clips import Clip
from commands import shell, execute
from command_clips import paired, note, remote_ref, show_jobs
from peer_lab import Lab
from routing_clips import book
from transfer_clips import add


def locations(binary, topic):
    titles = {
        "F36": "Change the receive mode from the shell",
        "F37": "Set a new inbox for future downloads",
        "F38": "Add a location for one sender",
        "F39": "Rename a destination by ID",
        "F40": "Allow a sender from the shell",
        "F41": "Revoke a specific grant from the shell",
        "F42": "Choose whether to share a short folder hint",
        "F43": "Read a receiver’s approved locations",
        "F44": "Save a receiver preference from the shell",
        "F45": "Reset a saved receiver preference",
        "F83": "Remove a destination and keep the files",
    }
    with Lab(binary) as lab:
        sender, receiver = paired(lab)
        folder = lab.home("Studio") / "Archive"
        if topic >= "F39":
            private = topic in ("F39", "F40")
            options = [] if private else ["--sender", sender]
            d = book(lab, "add", "Media", folder, *options)["entries"][0]
        if topic == "F83":
            file = folder / "Notes.txt"
            file.write_text("Saved copy\n")
        elif topic >= "F43":
            source(lab, topic, titles[topic], receiver, folder, d)
            return
        with shell(lab, "Studio") as ui:
            c = Clip(
                binary,
                topic,
                titles[topic],
                ui,
                prerequisite="Run on the receiver. Check the identity of a sender before granting permission.",
            )
            execute(
                c, "gosync destinations list", "Check the profile name, mode and default inbox.", "Default inbox"
            )
            if topic == "F36":
                execute(c, "gosync destinations mode manual", "Hold new offers for review.", "Receiving manual")
                assert book(lab)["device"]["mode"] == "manual"
                execute(
                    c,
                    "gosync destinations mode off",
                    "Ignore new offers while keeping current jobs.",
                    "Receiving off",
                )
                assert book(lab)["device"]["mode"] == "off"
                execute(c, "gosync destinations mode automatic", "Return to automatic receipt.")
                assert book(lab)["device"]["mode"] == "automatic"
                c.finish("Studio can receive downloads unattended again. Existing files did not move.")
                return
            if topic == "F37":
                execute(c, "mkdir ~/Archive", "Create a dedicated private inbox.")
                execute(
                    c,
                    "gosync destinations default ~/Archive",
                    "Save the location for future incoming downloads.",
                    "/Studio/Archive",
                )
                assert Path(book(lab)["default"]["path"]) == folder
                job = add(lab, "Coastline")
                lab.verify(job, "Studio", "Atlas")
                show_jobs(c, "/Archive/Coastline.bin", "Inspect a new file started on Atlas.")
                assert Path(lab.job("Studio", job)["path"]).parent == folder
                c.finish("The next automatic download was published in Archive without an approval prompt.")
                return
            if topic in ("F38", "F40", "F41"):
                show_jobs(c, "Atlas", "Find the full device ID for Atlas on this network.")
                note(c, "sender", sender, "Verify the identity and copy the sender ID.")
            if topic == "F38":
                execute(c, "mkdir ~/Archive", "Prepare the local folder.")
                execute(
                    c,
                    'gosync destinations add Media ~/Archive --sender "$sender"',
                    "Add the label Media and authorize Atlas.",
                    "1 sender",
                )
                entry = book(lab)["entries"][0]
                assert len(entry["senders"]) == 1 and entry["senders"][0] == sender
                assert not entry.get("show_path")
                c.finish("Atlas can request Media. No folder hint is shared.")
                return
            note(c, "loc", d["id"], "Copy Media’s full local destination ID.")
            if topic == "F83":
                execute(c, 'gosync destinations remove "$loc"', "Remove this location from the receiver’s list.")
                execute(c, "gosync destinations list | jq '.entries'", "The list is now empty on Studio.", "[]")
                execute(c, "cat ~/Archive/Notes.txt", "Read an existing file in the same directory.", "Saved copy")
                assert not book(lab)["entries"] and not book(lab, "list", "--peer", receiver, who="Atlas")["entries"]
                assert file.read_text()=="Saved copy\n"
                c.finish("Studio stopped offering Media to Atlas. The original file remained in Archive.")
            elif topic == "F39":
                execute(c, 'gosync destinations rename "$loc" Films', "Change only the display name.", "Films")
                execute(c, "gosync destinations list", "Verify that the entry still points to Archive.")
                entry = book(lab)["entries"][0]
                assert entry["id"] == d["id"] and entry["label"] == "Films" and Path(entry["path"]) == folder
                c.finish("Films has the same destination ID and local directory as Media.")
            elif topic == "F40":
                execute(
                    c,
                    'gosync destinations allow "$loc" --sender "$sender"',
                    "Grant this sender access to the selected location.",
                    "1 sender",
                )
                assert book(lab, "list", "--peer", receiver, who="Atlas")["entries"][0]["id"] == d["id"]
                c.finish("Atlas can now select Media for new copies.")
            elif topic == "F41":
                execute(
                    c,
                    'gosync destinations revoke "$loc" --sender "$sender"',
                    "Withdraw the sender’s permission to request Media.",
                    "0 senders",
                )
                assert not book(lab, "list", "--peer", receiver, who="Atlas")["entries"]
                assert folder.is_dir()
                c.finish("The sender no longer sees Media. The directory remains on Studio.")
            elif topic == "F42":

                def hint():
                    return book(lab, "list", "--peer", receiver, who="Atlas")["entries"][0].get("path")

                assert not hint()
                execute(
                    c,
                    'gosync destinations display "$loc" --show-path=true',
                    "Share only the last folder name with authorized senders.",
                )
                assert hint() == "Archive"
                with shell(lab) as other:
                    c.ui = other
                    execute(
                        c,
                        "gosync destinations list --peer " + receiver,
                        "Atlas can now see the hint Archive beside Media.",
                        "Archive",
                    )
                    assert str(folder) not in other.text()
                    c.ui = ui
                    execute(
                        c,
                        'gosync destinations display "$loc" --show-path=false',
                        "Stop sharing the hint from Studio.",
                    )
                    assert not hint()
                    c.ui = other
                    execute(
                        c,
                        "gosync destinations list --peer " + receiver,
                        "Read the label again. The new response omits Archive.",
                    )
                    c.finish("The folder hint disappeared. The sender still has access by label.", poster=3)


def source(lab, topic, title, peer, folder, d):
    if topic == "F45":
        book(lab, "remember", peer, d["id"] + "@" + str(d["revision"]), who="Atlas")
    with shell(lab) as ui:
        c = Clip(
            lab.binary,
            topic,
            title,
            ui,
            prerequisite="Run on Atlas. Studio is a directly connected paired device that has granted access to Media.",
        )
        show_jobs(c, "Studio", "Identify the receiving device in the peer list.")
        if topic == "F43":
            note(c, "peer", peer, "Use Studio’s full ID.")
            execute(
                c, 'gosync destinations list --peer "$peer"', "Read Media’s location ID and revision.", "Media"
            )
            assert str(folder) not in ui.text()
            execute(
                c,
                'gosync destinations list --peer "$peer" | jq ".entries[].available"',
                "Check that this location is currently available.",
                "true",
            )
            c.finish(
                "Atlas saw only approved entries and an inbox option. The private local path stayed on Studio.",
                poster=2,
            )
            return
        if topic == "F44":
            remote_ref(c, peer, d)
            execute(
                c,
                'gosync destinations remember "$peer" "$ref"',
                "Save this preference for future downloads from Atlas.",
                "Remembered for",
            )
            assert book(lab, who="Atlas")["preferences"][peer]["id"] == d["id"]
            target = folder
        else:
            note(c, "peer", peer, "Set the receiver ID you want to reset.")
            execute(c, "gosync destinations list", "Review the remembered folder on the source.", "Remembered for")
            execute(
                c,
                'gosync destinations reset "$peer"',
                "Clear the remembered choice for this device.",
                "Future downloads",
            )
            assert not book(lab, who="Atlas").get("preferences")
            target = Path(book(lab)["default"]["path"])
        job = add(lab, "Coastline")
        lab.verify(job, "Atlas", "Studio")
        assert Path(lab.job("Studio", job)["path"]).parent == target
        with shell(lab, "Studio") as receiver:
            c.ui = receiver
            show_jobs(c, "/" + target.name + "/Coastline.bin", "Inspect the next completed download on Studio.")
            c.finish("The next download arrived automatically in " + target.name + " on Studio.", poster=-2)
