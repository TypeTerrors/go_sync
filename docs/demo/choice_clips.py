"""Source side review, remembered assignments, duplicates and stale grants."""

from pathlib import Path

from clips import Clip
from peer_lab import Lab, MIB, until
from peer_routes import destinations
from receiving import settings
from routing_clips import keys, book, receive, release, latest
from transfer_clips import add


def location(ui, label="Media"):
    keys(ui, "↓", "→")
    ui.wait(label)
    keys(ui, "↓", "Enter")
    ui.wait("All eligible devices")


def choose(binary, topic, ready, screen):
    with Lab(binary, size=16 * MIB, delay=0.001) as lab:
        peers = {"Studio": "Media"}
        if topic == "D15":
            peers["Mini"] = "Projects"
        lab.setup(["Atlas", *peers])
        lab.feed.limit = 5 * MIB
        aid = destinations(lab, peers)
        studio = book(lab)["device"]["id"]
        d = book(lab)["entries"][0]
        if topic == "D15":
            batch(lab, screen, peers)
            return
        if topic == "D21":
            offline(lab, screen)
            return
        if topic == "D22":
            duplicate(lab, screen)
            return
        if topic in ("D13", "D28"):
            stale(lab, screen, topic, aid, d)
            return
        if topic != "D23":
            book(lab, "remember", studio, d["id"] + "@" + str(d["revision"]), who="Atlas")
        with screen(lab) as ui:
            ui.send("coast\r")
            ui.wait("Coastline After Dark")
            if topic == "D23":
                keys(ui, "u", "↓")
                c = Clip(
                    binary,
                    topic,
                    "Remember where Studio should save downloads",
                    ui,
                    prerequisite="Studio shared Media with Atlas. On Atlas press **u** in results and highlight Studio.",
                )
                c.show("Start", "Leave automatic routing on. Only Studio needs a preference.", "All eligible")
                c.press("→", "Open the list supplied by Studio.", "Media")
                c.press("↓", "Choose Media as the usual destination.")
                c.press("s", "Save this preference on Atlas for future downloads.", "Saved for future")
                assert book(lab, who="Atlas")["preferences"][studio]["id"] == d["id"]
                c.press("Enter", "Use it for the first job as well.", "All eligible")
                c.press("Enter", "Return to results.", "Receivers saved")
                c.press("d", "Start the first title.", "Coastline.bin")
                first = latest(lab)
                release(lab, first)
                assert Path(lab.job("Studio", first)["path"]).parent.name == "Media"
                c.press("↓", "Choose a second title. Leave Receivers closed.", "› Coastline After Dark")
                c.press(
                    "d", "Start it directly. The saved location applies automatically.", "Coastline-After-Dark.bin"
                )
                second = latest(lab)
                assert second != first
                release(lab, second)
                assert Path(lab.job("Studio", second)["path"]).parent.name == "Media"
                with screen(lab, "Studio") as receiver:
                    keys(receiver, "Esc", "f")
                    c.ui = receiver
                    c.show(
                        "Studio",
                        "Check the published path for the second title.",
                        "/Media/Coastline-After-Dark.bin",
                    )
                    c.finish(
                        "Both titles arrived in Media. The second job needed no additional choices.", poster=3
                    )
            else:
                keys(ui, "u", "↓", "→")
                ui.wait("Remembered")
                once = topic == "D24"
                c = Clip(
                    binary,
                    topic,
                    "Use Studio’s inbox for one download" if once else "Clear a remembered destination",
                    ui,
                    prerequisite="Atlas already remembers Media. Open **u**, highlight Studio and press **→**.",
                )
                c.show("Start", "Look for Remembered near the bottom of the menu.", "Media")
                c.press("↑", "Highlight Default inbox.")
                if not once:
                    c.press("s", "Clear the saved choice for Studio.", "Saved choice cleared")
                    assert not book(lab, who="Atlas").get("preferences")
                c.press("Enter", "Use the default inbox for this title.", "All eligible")
                c.press("Enter", "Return to the results.", "Receivers saved")
                if once:
                    c.press("d", "Review the one-time location before starting.", "Review download")
                    assert "Default inbox" in ui.text()
                    c.press("Enter", "Start this job with Studio’s own inbox.", "Coastline.bin")
                else:
                    c.press("d", "Start this title using the receiver’s own default.", "Coastline.bin")
                job = latest(lab)
                release(lab, job)
                assert Path(lab.job("Studio", job)["path"]).parent.name == "GoSync"
                c.press("u", "Open Receivers for your next download.", "All eligible")
                c.press("↓", "Check Studio’s destination for the next file.", "Media" if once else "Default inbox")
                if once:
                    assert book(lab, who="Atlas")["preferences"][studio]["label"] == "Media"
                    c.finish("This file arrived in the inbox. The next one will use Media again.", poster=4)
                else:
                    assert "Media" not in ui.text()
                    c.finish(
                        "The saved preference is gone. Studio’s own inbox applies to future downloads.", poster=2
                    )


def batch(lab, screen, peers):
    with screen(lab) as ui:
        ui.send("coast\r")
        ui.wait("Coastline After Dark")
        keys(ui, "u")
        location(ui, "Projects")
        location(ui)
        c = Clip(
            lab.binary,
            "D15",
            "Review two destinations across a batch",
            ui,
            prerequisite="With **u**, a highlighted peer and **Right**, select Projects on Mini and Media on Studio. Keep both receivers enabled.",
        )
        c.show("Start", "Check both assigned folders in the receiver list.", "Projects")
        c.press("Enter", "Return to the two matching results.", "Receivers saved")
        c.press("Space", "Mark Coastline.")
        c.press("↓", "Highlight the next title.")
        c.press("Space", "Mark the second title too.")
        c.press("d", "Review the batch. Each receiver has its own destination.", "Review 2 downloads", ms=3100)
        assert not lab.feed.hits and all(label in ui.text() for label in peers.values())
        c.press("Enter", "Start both jobs with the reviewed locations.", "Queued 2")
        jobs = lab.downloads("Atlas", "list")["jobs"]
        assert len(jobs) == 2
        for job in jobs:
            for n, label in peers.items():
                assert Path(receive(lab, job["id"], n)["folder"]).name == label
        release(lab, jobs[0]["id"], "Atlas", *peers)
        lab.verify(jobs[1]["id"], "Atlas", *peers)
        for j in jobs:
            for n, label in peers.items():
                assert Path(lab.job(n, j["id"])["path"]).parent.name == label
        assert sum(lab.feed.hits.values()) == 2
        c.press("j", "Both jobs are now in history.", "2 jobs")
        c.finish("Two downloads produced six verified copies. Both remote folders matched the review.", poster=5)


def offline(lab, screen):
    lab.downloads("Studio", "stop")
    until("offline", lambda: any(not p["online"] for p in lab.downloads("Atlas", "list")["peers"]))
    with screen(lab) as ui:
        ui.send("coast\r")
        ui.wait("Coastline After Dark")
        c = Clip(
            lab.binary,
            "D21",
            "Use automatic routing while a peer is offline",
            ui,
            prerequisite="Studio has disconnected. Older receivers also use their own inbox until they support approved destinations.",
        )
        c.show("Start", "A paired peer is currently unavailable.")
        c.press("u", "Find Studio marked offline.", "offline")
        c.press("↓", "Check the explanation below the device list.", "reconnect to request")
        c.press("→", "Only the default is available while Studio is offline.", "Default inbox")
        assert "Media" not in ui.text()
        c.press("Esc", "Leave the destination unchanged.", "All eligible")
        c.press("Enter", "Keep all eligible devices, including late joiners.", "Receivers saved")
        c.press("d", "Start the download without waiting for Studio.", "Coastline.bin")
        job = latest(lab)
        lab.start("Studio", "Atlas")
        receive(lab, job)
        c.press("3", "When Studio reconnects, it receives a copy.", "Studio")
        release(lab, job)
        assert Path(lab.job("Studio", job)["path"]).parent.name == "GoSync"
        c.show("Ready", "Studio finished in its own default inbox.", "All copies ready")
        c.finish("An offline peer could join later. No remote folder was requested.", poster=3)


def duplicate(lab, screen):
    job = add(lab, "Coastline")
    receive(lab, job)
    with screen(lab) as ui:
        ui.send("coast\r")
        ui.wait("Coastline After Dark")
        c = Clip(
            lab.binary,
            "D22",
            "Recognize a duplicate download",
            ui,
            prerequisite="Coastline is active with the default inbox. This example tries the same link with a different destination.",
        )
        c.show("Start", "Coastline already has an active transfer below the results.", "Coastline.bin")
        c.press("u", "Check the receiver for the next submission.", "All eligible")
        c.press("↓", "Highlight Studio.")
        c.press("→", "Choose a new destination for the duplicate request.", "Media")
        c.press("↓", "Highlight Media.")
        c.press("Enter", "Apply this choice to Studio.", "All eligible")
        c.press("Enter", "Return to the same result.", "Receivers saved")
        c.press("d", "Review the proposed destination.", "Review download")
        c.press("Enter", "The existing job opens with its destinations unchanged.", "Already active", ms=3000)
        c.press("↓", "Check Studio’s actual destination in the existing job.", "Default inbox")
        assert latest(lab) == job and len(lab.downloads("Atlas", "list")["jobs"]) == 1
        release(lab, job)
        assert Path(lab.job("Studio", job)["path"]).parent.name == "GoSync" and sum(lab.feed.hits.values()) == 1
        c.finish(
            "The active job kept its inbox. No second request was sent. Use **m** to request a move during receipt.",
            poster=8,
        )


def stale(lab, screen, topic, aid, d):
    with screen(lab) as ui:
        ui.send("coast\r")
        ui.wait("Coastline After Dark")
        keys(ui, "u")
        location(ui)
        keys(ui, "Enter", "d")
        ui.wait("Review download")
        if topic == "D13":
            with screen(lab, "Studio") as receiver:
                settings(receiver)
                c = Clip(
                    lab.binary,
                    topic,
                    "Revoke a sender’s folder access",
                    receiver,
                    prerequisite="Atlas is reviewing a request for Media. On Studio open **F2 → 4 Settings**.",
                )
                c.show("Studio", "Check that you are on the receiving device.", "Invitation group")
                c.press("d", "Open Receiving.", "Default inbox")
                c.press("↓", "Highlight the shared location.", "1 sender")
                c.press("Enter", "Check the identity of the trusted sender.", "Trusted senders")
                c.press("Space", "Remove the grant from Atlas.", "Sender permissions saved")
                c.press("Esc", "Media is now private.", "Private")
                c.ui = ui
                c.show("Atlas", "The sender was still reviewing the earlier choice.", "Media")
                c.press("Enter", "The old choice is blocked before downloading anything.", "Check destination")
                assert not book(lab)["entries"][0].get("senders") and not lab.feed.hits
                c.finish("The grant is gone. Atlas needs a fresh destination before the first request.", poster=4)
            return
        book(lab, "revoke", d["id"], "--sender", aid)
        ui.send("\r")
        ui.wait("Check destination")
        before = latest(lab)
        c = Clip(
            lab.binary,
            topic,
            "Correct a blocked download destination",
            ui,
            prerequisite="The receiver revoked a previous selection before a download started.",
        )
        c.show("Start", "Look for Check destination beside the blocked download.", "Check destination")
        c.press("3", "Focus the affected job in Transfers.", "Correct destinations")
        c.press("u", "Edit the blocked job’s receiver choices.", "Correct destinations")
        c.press("↓", "Highlight the receiver that needs a new choice.")
        c.press("→", "Read the warning and the current available choices.", "Previous choice changed")
        c.press("Enter", "Select Default inbox for this receiver.", "All eligible")
        c.press("Enter", "Review the replacement before any data is fetched.", "Replace the blocked")
        assert not lab.feed.hits
        c.press("Enter", "Submit once with the corrected destination.")
        after = until(
            "new submission",
            lambda: next((j["id"] for j in lab.downloads("Atlas", "list")["jobs"] if j["id"] != before), None),
        )
        release(lab, after)
        assert sum(lab.feed.hits.values()) == 1 and Path(lab.job("Studio", after)["path"]).parent.name == "GoSync"
        c.show("Ready", "Both devices verified the corrected download.", "All copies ready")
        c.finish("GoSync verified the new destination before making a single upstream request.", poster=6)
