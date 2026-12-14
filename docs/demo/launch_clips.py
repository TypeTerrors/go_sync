"""Record launch, identity, startup and detach behavior on the selected profile."""
import json
import os
import secrets
import subprocess
from clips import Clip
from commands import shell, line, prompt, execute
from peer_lab import Lab, MIB, until


def stopped_pair(lab):
    lab.setup()
    lab.reservations.pop("Atlas").close()
    (lab.profile("Atlas")/"host-options.json").write_text(json.dumps({
        "name":"Atlas", "no-mdns":"true", "no-dht":"true", "port":str(lab.ports["Atlas"])}))
    lab.start("Studio", "Atlas")
    assert not lab.command("Atlas","peer","status")["running"]


def automatic(binary, topic, ready):
    if os.getenv("GOSYNC_PRIVATE_LAN") != "1":
        raise RuntimeError("Use docs/demo/isolated.sh for this recording")
    named = topic == "A24"
    phrase = secrets.token_hex(20)
    with Lab(binary, size=8*MIB, delay=.002) as lab:
        for name in ("Atlas", "Studio"):
            lab.setup([name])  # Keep independent identities. No invitations.
        args = ["--network", phrase] if named else []
        lab.command("Studio", "--service", "--name", "Studio", *args)
        with shell(lab) as term:
            if named:
                c = Clip(binary, topic, "Use a shared LAN phrase", term,
                         prerequisite="Start Studio with `gosync --service --network -`. Pick a long, random phrase. Use the same phrase on Atlas.")
                prompt(c, "gosync --mode=terminal --network -", "Use a dash to keep the phrase out of shell history.")
                c.press("Enter", "Type the shared phrase. The terminal hides your input.", "Shared network phrase")
                term.send(phrase+"\r", .1)
                c.show("Enter", "Check for Named LAN at the top of Search.", "Named LAN")
                ready(lab)
                c.show("Online", "Studio has proved it knows the same phrase.", "1 peer")
                c.press("F2", "Open the menu to find Peers.", "Peers")
                c.press("3", "Check the other computer in Peers.", "Studio")
                assert phrase.encode() not in term.raw
                c.finish("The profile remembers a derived key. Future launches can omit `--network`. A different phrase cannot join this LAN.")
            else:
                c = Clip(binary, topic, "Discover download peers automatically", term,
                         prerequisite="Use a trusted private LAN. Studio is running `gosync --service`. Both devices have fresh profiles.")
                line(c, "gosync --service --name Atlas", "Start a receiving service on Atlas.", "Running  ·  PID")
                ready(lab)
                prompt(c, "gosync", "Attach to the same service from this shell.")
                c.press("Enter", "The header shows Open LAN and one other computer.", "1 peer")
                assert "Open LAN" in term.text()
                c.press("F2", "Open the menu to find Peers.", "Peers")
                c.press("3", "Find Studio in Peers. No invitation was needed.", "Studio")
                lab.feed.limit = 3*MIB
                job = lab.downloads("Studio", "add", lab.feed.url("Harbor"))["id"]
                until("partial copy on Atlas", lambda: lab.job("Atlas", job, minimum=3*MIB))
                c.press("Esc", "Return to Downloads while Studio is downloading.", "Harbor.bin")
                c.press("Esc", "Leave the search field to use navigation shortcuts.")
                c.press("3", "Expand Transfers to see the first chunks on Atlas.", "Harbor.bin")
                lab.feed.limit = lab.feed.size
                lab.verify(job, "Studio", "Atlas")
                assert sum(lab.feed.hits.values()) == 1
                c.show("Ready", "Both copies are verified.", "All copies ready")
                c.finish("Atlas automatically received a download started on Studio. Both copies match and only Studio fetched the original.", poster=-2)


def private_interface(binary):
    if os.getenv("GOSYNC_PRIVATE_LAN") != "1":
        raise RuntimeError("Use docs/demo/isolated.sh for this recording")
    from peer_sources import SourceLab

    with SourceLab(binary) as lab:
        lab.setup(["Atlas"])
        with shell(lab) as term:
            c = Clip(binary, "A34", "Choose one interface for a private LAN", term,
                     prerequisite="Use a fresh profile on Linux or macOS. Replace `mirror0` with the name on this computer. Choose a strong shared phrase.")
            execute(c, "gosync peer interfaces", "Find the local interface facing the other devices.",
                    "10.71.0.1", ms=3500)
            prompt(c, "gosync --service --network - --lan-interface mirror0",
                   "Start a private receiver on that interface.")
            c.press("Enter", "Enter the same phrase on each device. Input stays hidden.", "Shared network phrase", ms=3200)
            previous = os.stat(term.status_file).st_size
            term.send(lab.phrase + "\r", .1)
            until("the shell prompt", lambda: os.stat(term.status_file).st_size > previous)
            c.show("Enter", "Check Named LAN and the selected address.", "Running  ·  PID", ms=4200)
            execute(c, "gosync --status", "Check the interface again without restarting the service.",
                    "Interface", ms=4500)
            s = lab.command("Atlas", "peer", "status", "--json")
            assert s["lan"] == "named" and s["lan_interface"] == "mirror0" and s["lan_address"] == "10.71.0.1"
            assert lab.phrase.encode() not in term.raw
            c.finish("The profile remembers the interface. If the link goes down, restore it and restart the service.", poster=-2)


def startup(binary, topic, ready, screen):
    if topic == "A34":
        return private_interface(binary)
    if topic in ("A23", "A24"):
        return automatic(binary, topic, ready)
    title = {"A05": "Start a send-only terminal",
             "A06": "Run in the background and attach to it",
             "A07": "Run under a foreground supervisor",
             "A08": "Create an invitation-only group",
             "A09": "Issue a private invitation",
             "A10": "Join an invitation-only group",
             "A11": "Download on this computer only",
             "A12": "Choose an existing peer and keep its history",
             "A13": "Upgrade a legacy workspace deliberately",
             "A14": "Connect by address without multicast",
             "A17": "Close the terminal and leave a job running",
             "A18": "Check a stopped peer without starting it",
             "A19": "Stop the peer that owns a running job",
             "A22": "Leave first launch without enrolling"}[topic]
    with Lab(binary, size=30*MIB, delay=.001) as lab:
        def status():
            return lab.command("Atlas", "peer", "status")
        if topic == "A13":
            # The legacy file is inspected offline. Only the new TLS peer
            # runs, with a synthetic name and both discovery systems off.
            return profiles(lab, topic, title, ready, screen)
        if topic in ("A22","A08","A09","A10","A11","A12","A14","A07"):
            return identity(lab, topic, title, ready, screen)
        if topic in ("A05", "A06"):
            if os.getenv("GOSYNC_PRIVATE_LAN") != "1":
                raise RuntimeError("Use docs/demo/isolated.sh for automatic discovery")
            lab.setup(["Atlas"])
            if topic == "A05":
                lab.setup(["Studio"])
                lab.command("Studio", "--service", "--name", "Studio")
            before = ("Studio is running `gosync --service` on this trusted LAN." if topic == "A05"
                      else "Use a terminal on the computer that should receive files. Choose a trusted LAN.")
        else:
            stopped_pair(lab)
            before = "Atlas and Studio have already been paired."
        with shell(lab) as term:
            c = Clip(binary, topic, title, term, prerequisite=before)
            if topic == "A18":
                prompt(c,"gosync --status","Check the selected profile. This command is read-only.")
                c.press("Enter","Stopped means there is no host for this profile.","Stopped")
                assert not status()["running"]
                line(c, "gosync peer status","Check again. The status check has left it stopped.",
                     lambda s: s.count("GoSync  ·  Stopped") == 2)
                assert not status()["running"] and not (lab.profile("Atlas")/"state"/"control.sock").exists()
                c.finish("No process or socket was created by the two status checks.")
                return
            if topic == "A05":
                line(c, "gosync peer status", "Start from an idle profile with no process.", "Stopped")
                prompt(c,"gosync","Start Downloads without a background service.")
                c.press("Enter","Check Send only. Search already has focus.", "Send only")
                ready(lab)
                c.show("Online","Studio appears without opening a second window.", "Automatic copies")
                c.type("coast","Type immediately. Search already has focus.")
                c.press("Enter","Read the matching results while the peer stays online.", "Coastline After Dark")
                assert status()["role"]=="interactive"
                c.finish("Closing the last terminal ends this session. Downloads started elsewhere stay on the other devices.",poster=3)
                return
            if topic == "A06":
                prompt(c,"gosync --service","Run a peer without opening either interface.")
                c.press("Enter","This computer now accepts new downloads in the background.", "Running  ·  PID")
                first=status()["pid"]
                line(c,"gosync --status","The same process is online. Check the matching PID.",
                     lambda s: s.count(f"PID {first}") == 2)
                prompt(c,"gosync","Attach to this peer from your shell.")
                c.press("Enter","Connected to service means this peer can receive.", "Connected to service")
                c.press("Ctrl+C", "Close this view. The service keeps running.", "Atlas $")
                assert status()["pid"]==first
                c.finish("Both commands used a single peer. The detached host stays up when you close the interface.",poster=2)
                return
            line(c, "gosync --service", "Start a background peer and check its PID.", "Running  ·  PID")
            ready(lab)
            first=status()["pid"]
            lab.feed.limit=6*MIB
            job=lab.downloads("Atlas","add",lab.feed.url("Coastline"))["id"]
            until("receiver",lambda:lab.job("Studio",job,minimum=5*MIB))
            if topic=="A17":
                line(c,"gosync","Attach while the original download is still running.","Coastline.bin")
                c.press("Esc","Leave the search field to use navigation keys.")
                c.press("3","Check the progress on both devices before closing.", "Studio")
                c.press("Ctrl+C","Detach the interface. The background peer keeps running.","Atlas $")
                lab.feed.limit=20*MIB
                until("detached progress",lambda:lab.job("Studio",job,minimum=18*MIB))
                line(c,"gosync peer status","The PID is unchanged and the file has grown.","20 MiB")
                line(c,"gosync","Reopen the same job. Both devices have more data.","Coastline.bin")
                assert first==status()["pid"]
                lab.feed.limit=lab.feed.size
                lab.verify(job,"Atlas","Studio")
                c.show("Ready","Wait until both copies have been checked.","All copies ready")
                c.finish("Both devices progressed during the detach. The job ID and process ID stayed the same.",poster=-2)
                return
            line(c,"gosync peer status","Review the active job before stopping this profile.","Coastline.bin")
            line(c,"gosync peer stop","Read the warning. The active peer is still running.","--force")
            assert status()["pid"]==first
            line(c,"gosync peer stop --force","Confirm only when it is safe to interrupt this device.","Stopped")
            assert not status()["running"]
            term.send("\x0c")
            line(c,"gosync peer status","The selected peer is stopped. The tray alone cannot receive.","Stopped")
            line(c,"gosync --mode=background","Start it again explicitly and check its new PID.","Running  ·  PID")
            assert status()["pid"]!=first
            lab.feed.limit=lab.feed.size
            lab.verify(job,"Atlas","Studio")
            line(c,"gosync peer status","The saved job has finished on the restarted peer.","complete")
            c.finish("The stopped profile restarted under a new PID and finished the original job.", poster=3)

def identity(lab, topic, title, ready, screen):
    # Limit discovery to the disposable LAN. The fixture hostname is Atlas.
    if os.environ.get("GOSYNC_PRIVATE_LAN") != "1" or os.uname().nodename != "Atlas":
        raise RuntimeError("Use docs/demo/isolated.sh for this recording")
    if topic in ("A07","A12","A14"):
        return profiles(lab, topic, title, ready, screen)
    lab.setup(["Atlas"])
    if topic == "A22":
        with shell(lab) as term:
            c = Clip(lab.binary,topic,title,term,prerequisite="Use a new profile before choosing how to connect.")
            prompt(c,"gosync --setup","Open the optional wizard on a new profile.")
            c.press("Enter","Start with Solo. This is a preview.","Use this computer only")
            c.press("→","Switch to Cascade. Open LAN needs no password or invite.","Desktop PC")
            c.press("↓ × 6","Highlight Ask before receiving.","› ○ Ask before receiving",input="\x1b[B"*6)
            c.press("Space","Require approval for incoming files. Sending stays automatic.","● Ask before receiving")
            c.press("Enter","Review who can receive your downloads. Nothing has started.","Apply Open LAN",ms=3200)
            assert "You approve each job" in term.text()
            c.press("Esc","Go back to the draft.","● Ask before receiving")
            c.press("q","Cancel the whole wizard without applying.",lambda s:s.count("Atlas $")>=2)
            execute(c,"gosync peer status","The profile remains stopped.","Stopped")
            assert not (lab.profile("Atlas")/"group").exists()
            assert not (lab.profile("Atlas").parent/"selected-peer.json").exists()
            assert not lab.command("Atlas","peer","status")["running"]
            c.finish("The wizard created no identity or profile. GoSync stayed stopped.",poster=5)
        return
    if topic == "A09":
        lab.command("Atlas", "--mode=background", "--invite-only", "--name", "Atlas")
        with shell(lab) as term:
            c = Clip(lab.binary, topic, title, term, prerequisite="Only invitation groups need this step. Skip it for Open LAN or a shared password. Run on the computer that created the invitation group.")
            line(c,"gosync peer status","Check the issuing device and profile.", "Running  ·  PID")
            prompt(c,"gosync downloads invite --name Studio --out ./Invitation","Give the new device a name and use a new private directory.")
            c.press("Enter","Create a unique identity for Studio.", "Created peer Studio")
            invitation = lab.home("Atlas")/"Invitation"
            assert sorted(p.name for p in invitation.iterdir()) == ["ca.pem","peer-key.pem","peer.pem"]
            line(c,"ls -d ./Invitation","Transfer just this directory through a private channel.","./Invitation")
            c.finish("The invitation contains a private device key. Never share it with another device or send the group authority. Remove transport copies after enrolling Studio.",poster=2)
        return
    if topic=="A10":
        lab.home("Studio").mkdir()
        lab.ports["Studio"]=0
        invitation = lab.home("Studio")/"Invitation"
        lab.run("Atlas","downloads","invite","--name","Studio","--out",invitation)
        source = lab.command("Atlas","--mode=background","--invite-only","--name","Atlas")
        with lab.terminal("Studio","--mode=terminal","--setup") as term:
            c=Clip(lab.binary,topic,title,term,prerequisite="Only for invitation groups. Transfer this computer’s invitation privately and confirm the issuer. Open LAN and shared passwords skip this step.")
            c.show("Start","Run gosync --setup on the device receiving the invitation.","Setup wizard")
            c.press("2","Choose Cascade. Keep automatic sending and receiving.","Who can participate?")
            c.press("↓ × 2","Highlight individually invited computers.","› ○ Individually",input="\x1b[B"*2)
            c.press("Space","Select the advanced invitation option.","Create a group")
            c.press("↓ × 2","Highlight Group.","› Group",input="\x1b[B"*2)
            c.press("Space","Choose Join a group.","Join a group")
            c.press("↓ Space","Move to Invitation and edit the directory path.","Ctrl+U clears",input="\x1b[B ",ms=2400)
            c.paste("~/Invitation","Paste the path to the invitation directory.")
            c.press("Enter × 2","Keep the path and review the setup.","Review setup",input="\r\r")
            assert "Only devices with an identity" in term.text()
            c.press("a","Start this computer’s receiving service.","Connected to service")
            ready(lab, "Studio")
            c.press("Ctrl+P","Studio discovered Atlas automatically using mDNS.","Atlas")
            peer=lab.command("Studio","peer","status")
            assert source["group"]==peer["group"] and source["pid"]!=peer["pid"] and peer["discovery"]
            assert peer["role"]=="service" and not peer.get("lan")
            assert source["downloads"]["device"]["id"]!=peer["downloads"]["device"]["id"]
            c.finish("Both peers discovered each other without a manual address. The certificates belong to one group and two distinct devices.")
        return
    with lab.terminal("Atlas","--mode=terminal","--setup") as term:
        prerequisite = "Run `gosync --setup` on a new profile."
        if topic=="A08":
            prerequisite += " Use invitations only for individual device identities. Automatic LAN sharing and shared passwords skip this step."
        c=Clip(lab.binary,topic,title,term, prerequisite=prerequisite)
        c.show("Start","Review the three choices for this device.","Use this computer only")
        if topic=="A08":
            c.press("2","Choose Cascade for independent copies on other computers.","Desktop PC")
            c.press("↓ × 2","Highlight individually invited computers.","› ○ Individually",input="\x1b[B"*2)
            c.press("Space","Choose invitations. Keep Create a group on the first computer.","Create a group")
            c.press("↓ × 4","Highlight Send only for this temporary sender.","› ○ Send only",input="\x1b[B"*4)
            c.press("Space","Select Send only. Other computers can still receive files.","● Send only")
            c.press("Enter","Review the new private group and the local folder.","Review setup")
            assert "Only devices with an identity" in term.text() and "Send only" in term.text()
            c.press("a","Apply and open this computer as a sender.", "Search or paste")
            c.press("F2 4","Open the menu and choose Settings on the sender.","› Search sources",input="\x1bOQ4",ms=2400)
            c.press("↓","Highlight Connection details.","› Connection details")
            c.press("Enter","Check the security method and trust group.","Trust group")
            assert "Mutual TLS" in term.text()
            status=lab.command("Atlas","peer","status")
            assert status["group"] and status["discovery"] and not status["local_only"]
            assert status["role"]=="interactive" and not status.get("lan")
            c.finish("Atlas now owns this group. Issue a separate invitation for each additional device.")
        elif topic=="A11":
            c.press("Enter","Review the Solo profile and its local folder.","Review setup")
            c.press("a","Apply and check Local downloads only.","Local downloads only")
            c.type("coast","Type a short search on this computer.")
            c.press("Enter","Browse the matching results.","Coastline After Dark")
            c.press("d","Start a local download. No receiver is required.", "Coastline.bin")
            job=lab.downloads("Atlas","list")["jobs"][0]["id"]
            lab.verify(job,"Atlas")
            c.press("3","Only the source appears in the transfer tree.","On this device")
            status=lab.command("Atlas","peer","status")
            assert status["local_only"] and not status["discovery"]
            c.finish("The verified file is in your download folder. This profile does not advertise or mirror downloads.")

def profiles(lab, topic, title, ready, screen):
    from contextlib import contextmanager
    name="Atlas"
    home=lab.home(name)
    lab.setup([name] if topic in ("A07","A13") else ["Atlas","Studio"])
    @contextmanager
    def supervise(*args,config=None):
        child=subprocess.Popen([lab.binary,*args],env=lab.env(name),cwd=home,
                               stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL)
        def probe():
            if child.poll() is not None:
                raise RuntimeError("fixture host exited")
            return lab.command(name,"peer","status",*(["--config",config] if config else []))["running"]
        try:
            until("owned process",probe)
            yield child
        finally:
            if child.poll() is None:
                child.terminate()
                child.wait(timeout=15)
    if topic=="A07":
        with shell(lab) as term:
            c=Clip(lab.binary,topic,title,term,prerequisite="Use two shells. A supervisor such as a service manager can own the first command.")
            prompt(c,"gosync --service --foreground --name Atlas --no-mdns","Run the standalone peer in the foreground on this shell.")
            c.press("Enter","Leave this process running. Open a second shell.","listening")
            with shell(lab) as other:
                c.ui=other
                line(c,"gosync peer status","Check that the owner is foreground.","foreground")
                line(c,"gosync peer stop","The controller directs you to the process owner.","externally supervised")
                assert lab.command(name,"peer","status")["owner"]=="foreground"
            c.ui=term
            c.press("Ctrl+C","Return to the first shell. Stop the process you started.",lambda s:s.count("Atlas $")>=2)
            line(c,"gosync peer status","Confirm that the foreground peer stopped.","Stopped")
            assert not lab.command(name,"peer","status")["running"]
            c.finish("GoSync respected the external owner. The first shell controlled this host.",poster=3)
    if topic=="A12":
        lab.start("Atlas")
        job=lab.downloads(name,"add",lab.feed.url("Coastline"))["id"]
        lab.verify(job,name)
        host=lab.command(name,"peer","status")
        cfg=lab.profile(name).parent/"work.json"
        cfg.write_text(json.dumps({"state-dir":"previous","sync-folder":"work","insecure":True}))
        (cfg.parent/"desktop.json").write_text(json.dumps({"config":str(cfg)}))
        with lab.terminal(name,"--mode=terminal") as term:
            c=Clip(lab.binary,topic,title,term,prerequisite="GoSync found both a folder configuration and a previously used downloads profile. This menu appears only until you choose.")
            c.show("Start","Check both paths. Each profile keeps its own state.","Choose a profile")
            c.press("↓","Highlight the downloads profile that has the existing job.")
            c.press("Enter","Remember this selection and return to its history.","Coastline.bin")
            c.press("Esc","Leave search so you can open Jobs.")
            c.press("j","Check the existing file in Downloads.","Coastline.bin")
            assert lab.command(name,"peer","status")["pid"]==host["pid"]
            assert lab.job(name,job,"complete")
            c.finish("The existing job and PID survived selection. Use gosync peer select to choose another initialized profile.")
    if topic=="A13":
        (home/"Legacy").mkdir()
        (home/"Trusted").mkdir()
        # Inspect an inert, non-default example. Never bring an old
        # unauthenticated workspace online just to explain its policy.
        old=home/"legacy.json"
        history=home/"legacy.state"
        old.write_text(json.dumps({"sync-folder":str(home/"Legacy"), "state-dir":str(history),
                                   "insecure":True, "folder-id":"Legacy"}))
        raw=old.read_bytes()
        with shell(lab) as term:
            c=Clip(lab.binary,topic,title,term,prerequisite="Stop and back up the old workspace. Use jq to inspect a copy, a new empty Trusted folder and fresh state. Keep the authority private.")
            execute(c,"gosync config --config legacy.json | jq '{folder, insecure}'",
                    "Inspect the old file offline. An insecure workspace lacks authentication.",'"insecure": true',ms=2750)
            assert not history.exists()
            line(c,"gosync trust init --out ./authority","Create a private authority for the new workspace.","Created authority")
            line(c,"gosync trust issue --authority ./authority --name Atlas --out ./ID","Issue an identity to this device only.","Created peer")
            line(c,"gosync init --config secure.json --sync-folder Trusted --identity ID --folder-id Reef",
                 "Create the new config with a separate folder and shared folder ID.","Mutual TLS enabled")
            execute(c,"gosync config --config secure.json --insecure",
                    "A dry run rejects mixing open LAN mode and TLS.","cannot be combined",success=False)
            with supervise("--config","secure.json","--no-mdns","--no-dht","--device-name","Atlas",config="secure.json") as child:
                host=lab.command(name,"peer","status","--config","secure.json")
                assert host["pid"]==child.pid and not host["insecure"] and not host["discovery"]
                assert host["downloads"]["device"]["name"]==name
                line(c,"gosync peer status --config secure.json","Start the new workspace in another shell and check its status.","Running  ·  PID")
                with lab.terminal(name,"--mode=terminal","--config","secure.json") as check:
                    check.wait("Search or paste")
                    c.ui=check
                    c.press("F2","Open the menu in the terminal attached to secure.json.","Peers")
                    c.press("4","From the menu, open Settings on the new workspace.","› Receiving")
                    c.press("↑ × 2","Move past Setup wizard to Connection details.","› Connection details",input="\x1b[A"*2)
                    c.press("Enter","Verify mutual TLS on the replacement workspace.","Mutual TLS")
                assert not lab.command(name,"peer","status","--config","secure.json")["insecure"]
            assert old.read_bytes()==raw and not history.exists()
            c.finish("The original configuration and history stayed untouched. For the local test, start "
                     "the new workspace in another shell with "
                     "`gosync --config secure.json --no-mdns --no-dht --device-name Atlas`. "
                     "Attach with `gosync --mode=terminal --config secure.json` to check mutual TLS. "
                     "Give each additional device its own identity and the same folder ID.")
    if topic=="A14":
        lab.start("Atlas")
        with shell(lab,"Studio") as term:
            c=Clip(lab.binary,topic,title,term,prerequisite="Pair both devices first. The local example uses loopback. Substitute the other device’s LAN address and listening port.")
            prompt(c,"gosync --mode=background --no-mdns --peers 127.0.0.1:"+str(lab.ports[name]),
                   "Enter the known address of the other peer.")
            c.press("Enter","Start Studio with direct connections only.","Direct addresses")
            ready(lab,"Studio")
            line(c,"gosync peer status","Check the connected count without opening the tray.","1 online")
            line(c,"gosync --mode=terminal","Open Downloads on the same peer.","1 peer online")
            c.press("Esc","Leave the text field.")
            c.press("b","Find Atlas in the connected devices panel.","Atlas")
            assert not lab.command("Studio","peer","status")["discovery"]
            c.finish("Studio connected to the paired device by address with multicast disabled.")
