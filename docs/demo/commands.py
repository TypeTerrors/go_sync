"""A real interactive shell with disposable HOME, history and fixture files."""

from contextlib import contextmanager
import os
import shlex
import shutil
import tempfile
import time
from clips import Clip
from pty_screen import Screen


@contextmanager
def shell(lab, who="Atlas", **custom):
    env = lab.env(who)
    tools = lab.root / "bin"
    tools.mkdir(exist_ok=True)
    cli = tools / "gosync"
    if not cli.exists():
        cli.symlink_to(lab.binary)
    with tempfile.NamedTemporaryFile(dir=lab.root, delete=False) as statuses:
        report = 'printf "%s\\n" "$?" >> ' + shlex.quote(statuses.name)
    env.update(
        PATH=str(tools) + os.pathsep + env["PATH"],
        PS1="\\[\\e[38;5;79m\\]" + who + " $ \\[\\e[0m\\]",
        HISTFILE="/dev/null",
        PROMPT_COMMAND=report,
        INPUTRC="/dev/null",
        BASH_ENV="/dev/null",
        **custom,
    )
    bash = shutil.which("bash")
    with Screen([bash, "--noprofile", "--norc", "-o", "pipefail", "-i"], lab.home(who), env=env) as ui:
        ui.wait(who + " $")
        ui.status_file = statuses.name
        try:
            yield ui
        finally:
            if ui.process.poll() is None:
                ui.send("\x03", 0.1)
                ui.send("exit\r", 0.12)


def line(c: Clip, command, caption, wait=None, *, label="Run", ms=None):
    """Record actual command and output together. The caption includes the command in the guide."""
    c.ui.send(command + "\r", 0.35)
    c.show(label, caption, wait, ms)
    c.steps[-1]["command"] = command


def prompt(c: Clip, command, caption, label="Type"):
    c.ui.send(command, 0.2)
    c.show(label, caption)
    c.steps[-1]["command"] = command


def execute(c: Clip, command, caption, wait=None, *, label="Run", ms=None, success=True, timeout=25):
    """Wait for Bash to report completion outside the recorded screen."""
    path = c.ui.status_file
    before = os.stat(path).st_size
    c.ui.send(command + "\r", 0.14)
    deadline = time.monotonic() + timeout
    while os.stat(path).st_size <= before:
        if time.monotonic() > deadline:
            raise AssertionError(("no prompt", command, c.ui.text()))
        time.sleep(0.04)
    with open(path) as f:
        rc = int(f.read().splitlines()[-1])
    if (rc == 0) != success:
        raise AssertionError((command, rc, c.ui.text()))
    time.sleep(0.07)
    c.show(label, caption, wait, ms)
    c.steps[-1].update(command=command, exit_code=rc)
