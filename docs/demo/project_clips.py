"""Develop and recover a small Go project across two real permanent hosts."""

import os
from hashlib import sha256

from clips import Clip
from commands import execute, shell
from folder_clips import matching
from peer_lab import until
from permanent_lab import PermanentLab

MODULE = b"module example.org/prices\n\ngo 1.22\n"
START = b"package prices\n\nfunc Total(price int) int { return price }\n"
FIX = b"package prices\n\nfunc Total(price int) int { return price + 5 }\n"
TEST = b"""package prices

import "testing"

func TestTotal(t *testing.T) {
    if Total(45) != 50 {
        t.Error("missing $5 shipping fee")
    }
}
"""
CHECK = "go test -count=1"
PATH_FLAGS = " --sync-folder Shared --state-dir State --path price.go"


def project(binary, topic):
    if not __debug__ or os.getenv("GOSYNC_PRIVATE_LAN") != "1":
        raise RuntimeError("Run with assertions enabled through docs/demo/isolated.sh")
    if topic not in ("F94", "F95"):
        raise ValueError(topic)
    with PermanentLab(binary) as lab:
        lab.pair()
        a, b = (lab.folder(n) for n in lab.names)
        for name, folder in zip(lab.names, (a, b)):
            assert folder.resolve(strict=True) == lab.root / name / "Shared"
        files = {"go.mod": MODULE, "price.go": START if topic == "F94" else FIX}
        if topic == "F95":
            files["price_test.go"] = TEST
        for name, contents in files.items():
            with (a / name).open("xb") as f:
                f.write(contents)
        until(
            "project on Studio",
            lambda: all(matching(b / k, v) for k, v in files.items()),
        )
        # Keep compiler output out of both watched folders. Only local Go
        # and the standard library are needed, even on a cold build.
        env = {
            "GOTOOLCHAIN": "local",
            "GOPROXY": "off",
            "GOWORK": "off",
            "GOENV": "off",
            "GOCACHE": str(lab.root / "build-cache"),
        }
        with shell(lab, "Atlas", **env) as atlas, shell(lab, "Studio", **env) as studio:
            if topic == "F94":
                handoff(lab, a, b, atlas, studio)
            else:
                recover(lab, a, b, atlas, studio)


def handoff(lab, a, b, atlas, studio):
    c = Clip(
        lab.binary,
        "F94",
        "Continue a project on another computer",
        atlas,
        prerequisite="Atlas and Studio run permanent two-way sync on Shared. Both have Go 1.22 or later. "
        "The status check uses jq. Save the test and the fix in your editor. Wait for each change to "
        "arrive before switching computers.",
    )

    def synced():
        status = lab.command("Atlas", "status", "--state-dir", "State")
        return (
            status["running"]
            and status["files"] == 2
            and len(status.get("peers") or []) == 1
        )

    until("Atlas reports the project and one peer", synced)
    execute(
        c,
        """gosync status --state-dir State | jq '{running, files, peers: (.peers | length)}'""",
        "Check GoSync is running. Atlas sees two project files and one peer.",
        '"peers": 1',
        label="Atlas",
        ms=2700,
    )
    atlas.send("\x0c")
    execute(
        c,
        "cd Shared && cat price.go",
        "Atlas has a price calculator with no shipping fee.",
        "return price }",
        label="Atlas",
        ms=2600,
    )
    # Simulate an editor save on each host. The other copy must arrive
    # through GoSync before any test is run against it.
    with (a / "price_test.go").open("xb") as f:
        f.write(TEST)
    execute(
        c,
        "cat price_test.go",
        "Save a test on Atlas. A $45 order should cost $50.",
        "missing $5 shipping fee",
        label="Atlas",
        ms=3100,
    )
    execute(
        c,
        CHECK,
        "Run it once to see the missing fee.",
        "FAIL: TestTotal",
        label="Atlas",
        success=False,
        timeout=90,
        ms=2500,
    )
    until("test reached Studio", lambda: matching(b / "price_test.go", TEST))
    c.ui = studio
    execute(
        c,
        "cd Shared && cat price_test.go",
        "Switch to Studio. The test has already arrived.",
        "missing $5 shipping fee",
        label="Studio",
        ms=2600,
    )
    execute(
        c,
        CHECK,
        "Confirm the same test fails here.",
        "FAIL: TestTotal",
        label="Studio",
        success=False,
        timeout=90,
        ms=2200,
    )
    assert (b / "price.go").read_bytes() == START
    (b / "price.go").write_bytes(FIX)
    execute(
        c,
        "cat price.go",
        "Edit price.go on Studio to add $5 and save.",
        "return price + 5",
        label="Studio",
        ms=2700,
    )
    execute(c, CHECK, "The test now passes on Studio.", "PASS", label="Studio", ms=2400)
    until("fix reached Atlas", lambda: matching(a / "price.go", FIX))
    c.ui = atlas
    execute(
        c,
        "cat price.go && " + CHECK,
        "Back on Atlas, run the test against Studio’s fix.",
        "PASS",
        label="Atlas",
    )
    for folder in (a, b):
        assert (folder / "price_test.go").read_bytes() == TEST
        assert (folder / "price.go").read_bytes() == FIX
    c.finish(
        "Atlas sent the test to Studio. Studio sent the fix back. Both computers passed a fresh test run."
    )


def recover(lab, a, b, atlas, studio):
    c = Clip(
        lab.binary,
        "F95",
        "Recover a deleted project file",
        atlas,
        prerequisite="This disposable permanent workspace has Go and jq. A deletion on Atlas reaches Studio. "
        "Stop both services and back up the remaining files and private state before recovery. "
        "Use the receiving computer’s history. The computer that deleted the file may have no copy.",
    )
    execute(
        c,
        "cat Shared/price.go",
        "This file is on both computers before the accidental deletion.",
        "return price + 5",
        label="Atlas",
        ms=2700,
    )
    # Never publish a copyable deletion command. Only remove our own
    # single-link fixture after confirming its path and exact contents.
    victim = a / "price.go"
    assert victim.resolve(strict=True) == lab.root / "Atlas" / "Shared" / "price.go"
    assert (
        victim.is_file() and victim.stat().st_nlink == 1 and victim.read_bytes() == FIX
    )
    victim.unlink()
    until("deletion reached Studio", lambda: not (b / "price.go").exists())
    for n in lab.names:
        lab.stop(n)
    assert not victim.exists() and not (b / "price.go").exists()
    args = PATH_FLAGS.split()
    history = lab.command("Studio", "history", *args)
    assert len(history) == 1 and history[0]["hash"] == sha256(FIX).hexdigest()
    assert history[0]["bytes"] == len(FIX)
    c.ui = studio
    execute(
        c,
        "ls Shared && gosync peer status --config Sync.json --json | jq '{running}'",
        "Atlas deleted price.go. It’s gone on Studio too. Stop both services.",
        lambda s: "price_test.go" in s and '"running": false' in s,
        label="Studio",
        ms=2900,
    )
    execute(
        c,
        "mkdir -m 700 Recovery && cp -R Shared State Recovery/",
        "Save a private copy of Studio’s folder and state before restoring.",
        label="Backup",
        ms=2700,
    )
    backup = lab.home("Studio") / "Recovery"
    assert (backup / "Shared" / "price_test.go").read_bytes() == TEST
    assert (backup / "State" / "versions" / history[0]["id"]).read_bytes() == FIX
    execute(
        c,
        "list=$(gosync history" + PATH_FLAGS + ")",
        "Read Studio’s retained versions for just this file.",
        label="History",
        ms=2400,
    )
    execute(
        c,
        'echo "$list" | jq .',
        "Review the time, size and hash. This file has one version.",
        history[0]["hash"],
        label="Review",
        ms=3200,
    )
    execute(
        c,
        'id=$(echo "$list" | jq -er \'select(length==1) | .[0].id\') && echo "$id"',
        "Select only a single result. Check the ID before restoring.",
        lambda s: s.count(history[0]["id"][:64]) == 2,
        label="Select",
        ms=2800,
    )
    execute(
        c,
        "gosync restore" + PATH_FLAGS + ' --version "$id"',
        "Restore that version on Studio as a new edit.",
        label="Restore",
        ms=2700,
    )
    assert (b / "price.go").read_bytes() == FIX and not victim.exists()
    execute(
        c,
        "cat Shared/price.go",
        "Verify the recovered code on Studio. Restart both services.",
        "return price + 5",
        label="Studio",
        ms=2300,
    )
    for n in lab.names:
        lab.start(n)
    until("restored project reached Atlas", lambda: matching(victim, FIX))
    c.ui = atlas
    execute(
        c,
        "cd Shared && cat price.go && " + CHECK,
        "Atlas received the restored file. The test passes.",
        "PASS",
        label="Atlas",
        timeout=90,
    )
    for folder in (a, b):
        assert (folder / "price.go").read_bytes() == FIX
        assert (folder / "price_test.go").read_bytes() == TEST
    c.finish(
        "Studio retained the pre-deletion contents. Restoring there and restarting both peers brought "
        "the same bytes back to Atlas. Recovery depends on intact, unpruned history.",
        poster=7,
    )
