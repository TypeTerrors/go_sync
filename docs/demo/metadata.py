"""Pasted inputs against a real, loopback-only DHT and Go torrent client."""
import json
import os
from pathlib import Path
import subprocess
from clips import Clip
from peer_lab import Lab, MIB, until


def metadata(binary, topic, ready, screen):
    title = {"B15":"Paste a magnet and see what it contains",
             "B16":"Resolve a bare info hash",
             "B21":"Retry when metadata becomes available",
             "C07":"Read file sizes and per-file verification"}[topic]
    seed=os.environ.get("GOSYNC_DEMO_SEED")
    if not seed or os.environ.get("GOSYNC_PRIVATE_LAN")!="1":
        raise RuntimeError("Run via docs/demo/swarm.sh")
    with subprocess.Popen([seed], stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True) as fixture:
        try:
            data = json.loads(fixture.stdout.readline())
            def tell(cmd):
                fixture.stdin.write(cmd+"\n")
                fixture.stdin.flush()
                return int(fixture.stdout.readline())
            with Lab(binary) as lab:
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
