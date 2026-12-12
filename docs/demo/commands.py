"""A real interactive shell with disposable HOME, history and fixture files."""
from contextlib import contextmanager
import os
from pathlib import Path
import shutil
from clips import Clip
from pty_screen import Screen


@contextmanager
def shell(lab, who="Atlas", **custom):
    env = lab.env(who)
    tools = lab.root/"bin"
    tools.mkdir(exist_ok=True)
    cli = tools/"gosync"
    if not cli.exists():
        cli.symlink_to(lab.binary)
    env.update(PATH=str(tools)+os.pathsep+env["PATH"], PS1="\\[\\e[38;5;79m\\]"+who+" $ \\[\\e[0m\\]",
               HISTFILE="/dev/null", PROMPT_COMMAND="", INPUTRC="/dev/null", BASH_ENV="/dev/null",
               **custom)
    bash = shutil.which("bash")
    with Screen([bash, "--noprofile", "--norc", "-i"], lab.home(who), env=env) as ui:
        ui.wait(who+" $")
        try:
            yield ui
        finally:
            if ui.process.poll() is None:
                ui.send("\x03", .1)
                ui.send("exit\r", .12)


def line(c: Clip, command, caption, wait=None, *, label="Run", ms=None):
    """Record actual command and output together. The caption includes the command in the guide."""
    c.ui.send(command+"\r", .35)
    c.show(label,caption,wait,ms)
    c.steps[-1]["command"]=command


def prompt(c: Clip, command, caption, label="Type"):
    c.ui.send(command, .2)
    c.show(label,caption)
    c.steps[-1]["command"]=command
