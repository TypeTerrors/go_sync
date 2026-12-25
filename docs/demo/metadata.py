"""Search and pasted inputs against a real, loopback-only DHT and Go torrent client."""
import json
import os
from pathlib import Path
import re
import subprocess
from clips import Clip
from peer_lab import Lab, MIB, until


def unexpected_zip(lab, ui, data, tell):
    lab.feed.catalog = ["Orbit Studio"]
    lab.feed.url = lambda _: "magnet:?xt=urn:btih:" + data["hash"] + "&dn=Orbit+Studio"
    c = Clip(lab.binary, "B24", "Review an unexpected ZIP from search", ui,
             prerequisite="This example uses a private catalog and a generated ZIP. The title shown by the catalog can differ from the file in a torrent.")
    c.paste("Orbit", "Search for a title in the test catalog.")
    c.press("Enter", "Check the title of the selected result.", "Orbit Studio")
    c.press("d", "Start the metadata lookup.", "Finding metadata")
    tell("serve")
    ui.wait("Unexpected ZIP from search", 45)
    c.press("3", "Check the paused transfer and the actual filename.", "Review ZIP")
    c.press("p", "Review the ZIP before allowing any file data.", "Download this unexpected ZIP?", ms=3100)
    c.press("Esc", "Keep the download paused if you did not expect this file.", "Review ZIP")
    c.press("c", "Cancel the unexpected download.", "Cancel the local download")
    c.press("y", "Confirm cancellation.", "Canceled")
    assert not tell("sent") and not lab.downloads("Studio", "list")["jobs"]
    c.finish("The test source sent no file data and Studio received no job. If you intentionally requested the archive and trust its source, **y** on the ZIP review screen approves only that job.", poster=4)


def metadata(binary, topic, ready, screen):
    title = {"A32":"Download a torrent on this computer",
             "A33":"Send a torrent to another computer as it downloads",
             "A35":"Resume a paused torrent from the same link",
             "B15":"Paste a magnet and see what it contains",
             "B16":"Resolve a bare info hash",
             "B21":"Retry when metadata becomes available",
             "B24":"Review an unexpected ZIP from search",
             "C07":"Read file sizes and per-file verification"}[topic]
    seed=os.environ.get("GOSYNC_DEMO_SEED")
    if not seed or os.environ.get("GOSYNC_PRIVATE_LAN")!="1":
        raise RuntimeError("Run via docs/demo/swarm.sh")
    args = [seed, "--test-zip"] if topic == "B24" else [seed]
    with subprocess.Popen(args, stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True) as fixture:
        try:
            data = json.loads(fixture.stdout.readline())
            def tell(cmd):
                fixture.stdin.write(cmd+"\n")
                fixture.stdin.flush()
                return int(fixture.stdout.readline())
            with Lab(binary) as lab:
                if topic == "A35":
                    return resume_magnet(lab, data, tell, title)
                if topic == "A33":
                    return send_magnet(lab, data, tell, title)
                if topic == "A32":
                    return solo_magnet(lab, data, tell, title)
                # No invitations or manual addresses. Only the source can
                # query the fixture DHT. Studio must use the LAN protocol.
                for name in ("Atlas", "Studio"):
                    lab.setup([name])
                    flags = ["--no-dht"] if name == "Studio" else []
                    host = lab.command(name, "--mode=background", "--name", name, *flags)
                    assert host["lan"] == "open"
                for name in ("Atlas", "Studio"):
                    ready(lab, name)
                value=data["hash"]
                if topic=="B15":
                    value="magnet:?xt=urn:btih:"+value
                with screen(lab) as ui:
                    if topic == "B24":
                        return unexpected_zip(lab, ui, data, tell)
                    c=Clip(binary,topic,title,ui,prerequisite="This demonstration uses a private swarm and original test files. A live hash needs a reachable peer with metadata.")
                    if topic=="C07":
                        tell("serve")
                        job=lab.downloads("Atlas","add",value)["id"]
                        ui.wait("Field Recordings",40)
                        ui.send("\x1b")
                        ui.send("3")
                        c.show("Select","Select a multi-file download in Transfers.","Field Recordings")
                        c.press("f","See the file list, sizes, save location and verified shares.","Track 01.raw")
                        c.press("↓","Select the next file. The path appears below the table.","Track 02.raw")
                        c.press("PgDn","Move down one page of files.")
                        c.press("End","Jump to the final entry.","30 of 30")
                    else:
                        c.show("Start","Open the search field on the initiating device.")
                        c.paste(value, "Paste a magnet without a display name." if topic=="B15"
                                else "Paste only the 40 hexadecimal characters of the info hash.")
                        c.press("Enter","GoSync looks for a peer with the file metadata.","Finding metadata")
                        job=lab.downloads("Atlas","list")["jobs"][0]["id"]
                        if topic=="B21":
                            ui.wait("metadata unavailable",210)
                            assert lab.job("Atlas",job,"failed")
                            c.show("Timeout","After three minutes without metadata the job can be retried.","metadata unavailable",2800)
                            tell("serve")
                            c.press("3","Select Transfers when the seeder is back.","Retry")
                            c.press("r","Retry the same job. Keep its original info hash.")
                        else:
                            c.press("f","Inspect the pending job while its title is unknown.","File names and sizes")
                            tell("serve")
                        ui.wait("Field Recordings",65)
                        if topic=="B21":
                            c.press("f","Open the recovered list of files.","Track 01.raw")
                        else:
                            c.show("Found","The title, total size and nested file names came from a peer.","Track 01.raw")
                    for name in ("Atlas","Studio"):
                        done=until("album verified",lambda:lab.job(name,job,"complete"),45)
                        assert done["total"]==data["bytes"] and len(done["files"])==30
                        if name=="Atlas":
                            assert done["info_hash"]==data["hash"]
                        root=Path(data["path"])
                        for f in root.rglob("*.raw"):
                            assert (Path(done["path"])/f.relative_to(root)).read_bytes()==f.read_bytes()
                    assert tell("queries")>0 and not lab.feed.hits
                    ui.wait("SHA-256")
                    c.show("Verified","Read the final SHA-256 after all 30 files are complete.","100%")
                    if topic=="C07":
                        c.press("Esc","Return to the tree of verified copies.","All copies ready")
                        c.finish("Both devices verified all 30 files. The list spans multiple pages.",poster=4)
                    else:
                        c.finish("Atlas resolved the title from metadata. Studio received all 30 matching files over GoSync.")
        finally:
            fixture.stdin.close()

def resume_magnet(lab, data, tell, title):
    from commands import line, shell
    from peer_roles import quit_terminal, stopped

    lab.setup(["Atlas"])
    with lab.terminal("Atlas", "--mode=terminal", "--setup") as ui:
        ui.wait("Use this computer only")
        ui.send("\r")
        ui.wait("Review setup")
        ui.send("a")
        ui.wait("Local downloads only")
        tell("serve")
        ui.send("magnet:?xt=urn:btih:" + data["hash"] + "\r")
        ui.wait("Field Recordings", 60)
        jid = lab.downloads("Atlas", "list")["jobs"][0]["id"]
        until("verified prefix", lambda: lab.job("Atlas", jid, minimum=MIB))
        lab.downloads("Atlas", "pause", jid)
        ui.wait("Paused")
        quit_terminal(ui, warn=True)
    stopped(lab)
    saved = lab.profile("Atlas") / "host-options.json"
    assert json.loads(saved.read_text())["local-only"] == "true"
    with shell(lab) as ui:
        c = Clip(lab.binary, "A35", title, ui,
                 prerequisite="A torrent is paused in the same profile. The recording uses local-only setup and a private test swarm.")
        line(c, "gosync", "Reopen GoSync. Your unfinished download stays paused.", "Paused", ms=3200)
        c.paste(data["hash"], "Paste the original magnet or its info hash into Search.")
        c.press("Enter", "GoSync selects the existing transfer. Check the verified bytes.",
                "Already in Transfers", ms=3800)
        assert lab.job("Atlas", jid, "paused") and len(lab.downloads("Atlas", "list")["jobs"]) == 1
        c.press("p", "Resume this transfer when you are ready.", ms=2600)
        done = until("completed album", lambda: lab.job("Atlas", jid, "complete"), 90)
        c.show("Verified", "On this device means the local copy is complete.", "On this device", ms=3500)
        for track in Path(data["path"]).rglob("*.raw"):
            assert track.read_bytes() == (Path(done["path"]) / track.relative_to(data["path"])).read_bytes()
        assert tell("queries") > 0 and len(done["files"]) == 30
        c.finish("The original transfer finished with all 30 files. If the paused job is already selected, press **p** directly.", poster=2)


def solo_magnet(lab, data, tell, title):
    from commands import line, shell
    from peer_roles import stopped

    lab.setup(["Atlas"])
    with shell(lab) as ui:
        c = Clip(lab.binary, "A32", title, ui,
                 prerequisite="Use a magnet you have permission to download and share. This example uses a private test swarm on a trusted LAN with no GoSync receivers.")
        line(c, "gosync", "Start GoSync. The search field is ready for a link.", "No receivers yet", ms=2900)
        c.paste("magnet:?xt=urn:btih:" + data["hash"], "Paste a magnet link. A bare info hash works too.")
        c.press("Enter", "Start downloading. GoSync asks the swarm for the title.", "Finding metadata", ms=2600)
        job = lab.downloads("Atlas", "list")["jobs"][0]["id"]
        tell("serve")
        ui.wait("Field Recordings", 60)
        c.press("f", "Check the file list and the local save folder.", "Track 01.raw", ms=2900)
        done = until("solo torrent verified", lambda: lab.job("Atlas", job, "complete"), 55)
        assert len(done["files"]) == 30 and done["total"] == data["bytes"]
        assert done["info_hash"] == data["hash"] and not done.get("delivery", {}).get("shared")
        original, saved = Path(data["path"]), Path(done["path"])
        assert tell("queries") > 0 and not lab.feed.hits
        ui.wait("SHA-256")
        c.press("Esc", "Return to the download. All 30 files have been verified.", "Field Recordings")
        c.press("3", "Local only means there is no confirmed GoSync service copy.", "Local only · no service copy", ms=3000)
        c.press("Ctrl+C", "Close GoSync. The downloaded files stay on this computer.", "Atlas $")
        stopped(lab)
        for src in original.rglob("*.raw"):
            assert (saved / src.relative_to(original)).read_bytes() == src.read_bytes()
        c.finish("The torrent finished on Atlas without a second computer. Its files are in ~/Downloads/GoSync.", poster=-2)

def send_magnet(lab, data, tell, title):
    from commands import line, shell
    from peer_automatic import connected

    for name in ("Atlas", "Studio"):
        lab.setup([name])
    with shell(lab, "Studio") as receiver, shell(lab) as origin:
        c = Clip(lab.binary, "A33", title, receiver,
                 prerequisite="Use two computers on one trusted LAN. This recording uses a private torrent swarm and test files.")
        line(c, "gosync --service --name Studio", "Start a receiver on Studio. The name is optional.", "Running  ·  PID", ms=2900)
        c.ui = origin
        line(c, "gosync", "Open GoSync on Atlas. Studio appears automatically.", "Automatic copies", ms=2800)
        connected(lab, "Atlas", "Studio")
        c.paste("magnet:?xt=urn:btih:" + data["hash"], "Paste a magnet link on Atlas.")
        c.press("Enter", "Only Atlas needs the link.", "Finding metadata")
        job = lab.downloads("Atlas", "list")["jobs"][0]["id"]
        tell("serve")
        origin.wait("Field Recordings", 60)
        until("first verified chunk on Studio", lambda: lab.job("Studio", job, minimum=MIB))
        assert lab.job("Atlas", job)["state"] != "complete"
        c.press("3", "Watch Studio receive chunks while Atlas is downloading.",
                lambda s: "Field Recordings" in s and re.search(r"Studio.*\s[1-9]\d?%", s), ms=3600)
        source = Path(data["path"])
        for name in ("Atlas", "Studio"):
            done = until(name + " complete", lambda: lab.job(name, job, "complete"))
            assert len(done["files"]) == 30 and done["total"] == data["bytes"]
            for src in source.rglob("*.raw"):
                assert (Path(done["path"]) / src.relative_to(source)).read_bytes() == src.read_bytes()
        c.show("Ready", "Wait for Safe to disconnect. Check Studio’s completed copy.", "Safe to disconnect", ms=3200)
        c.press("Ctrl+C", "Close the laptop session. Studio keeps its copy.", "Atlas $")
        assert lab.job("Studio", job, "complete") and tell("queries") > 0
        c.finish("Studio saved a separate copy of all 30 files. Start another download on Atlas whenever you like.", poster=-3)
