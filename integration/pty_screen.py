"""Drive real terminal cells for integration checks and walkthrough recording."""
import fcntl
import os
import pty
import select
import signal
import struct
import subprocess
import termios
import threading
import time

import pyte


class TerminalScreen(pyte.Screen):
    """Preserve the shell while Bubble Tea owns the alternate buffer.

    pyte 0.8 tracks DEC private mode 1049 as a bit without switching
    buffers. Discarding the application's cells on exit matters when a
    walkthrough continues with another command in the original shell.
    """

    _primary = None

    def set_mode(self, *modes, **kwargs):
        if kwargs.get("private") and 1049 in modes and self._primary is None:
            self._primary = (self.buffer, self.cursor, self.margins, self.savepoints, self.lines, self.columns)
            self.buffer = self.buffer.copy()
            self.buffer.clear()
            self.cursor = pyte.screens.Cursor(0, 0, self.default_char)
            self.margins = None
            self.savepoints = []
            self.dirty.update(range(self.lines))
        super().set_mode(*modes, **kwargs)

    def reset_mode(self, *modes, **kwargs):
        super().reset_mode(*modes, **kwargs)
        if kwargs.get("private") and 1049 in modes and self._primary is not None:
            height, width = self.lines, self.columns
            self.buffer, self.cursor, self.margins, self.savepoints, self.lines, self.columns = self._primary
            self._primary = None
            self.resize(lines=height, columns=width)
            self.ensure_hbounds()
            self.ensure_vbounds()
            self.dirty.update(range(height))


class Screen:
    def __init__(self, command, home, cols=96, rows=28, env=None):
        self.home, self.cols, self.rows = home, cols, rows
        self.home.mkdir(exist_ok=True)
        self.master, slave = pty.openpty()
        fcntl.ioctl(slave, termios.TIOCSWINSZ, struct.pack("HHHH", rows, cols, 0, 0))
        self.screen = TerminalScreen(cols, rows)
        self.stream = pyte.Stream(self.screen)
        self.lock = threading.Lock()
        self.raw = bytearray()
        env = dict(env if env is not None else os.environ, HOME=str(self.home), XDG_CONFIG_HOME=str(self.home / ".config"),
                   TERM="xterm-256color", COLORTERM="truecolor", CLICOLOR_FORCE="1")
        env.pop("NO_COLOR", None)
        self.process = subprocess.Popen(command, stdin=slave, stdout=slave, stderr=slave,
                                        cwd=self.home, env=env, start_new_session=True)
        os.close(slave)
        self.stopped = threading.Event()
        self.reader = threading.Thread(target=self.read, daemon=True)
        self.reader.start()

    def read(self):
        import codecs
        decoder = codecs.getincrementaldecoder("utf-8")("replace")
        while not self.stopped.is_set():
            if not select.select([self.master], [], [], .1)[0]:
                continue
            try:
                data = os.read(self.master, 65536)
            except OSError:
                return
            if not data:
                return
            with self.lock:
                self.raw.extend(data)
                self.stream.feed(decoder.decode(data))
            # Termenv requests the background first and uses the later cursor
            # response to end the probe. Reversing them leaks OSC into a shell.
            if b"\x1b]11;?" in data:
                os.write(self.master, b"\x1b]11;rgb:1010/1a1a/2b2b\x1b\\")
            if b"\x1b[6n" in data:
                os.write(self.master, b"\x1b[1;1R")

    def resize(self, cols, rows):
        with self.lock:
            self.screen.resize(lines=rows, columns=cols)
            self.cols, self.rows = cols, rows
            fcntl.ioctl(self.master, termios.TIOCSWINSZ, struct.pack("HHHH", rows, cols, 0, 0))
        # The child runs in a separate session without a controlling TTY.
        self.process.send_signal(signal.SIGWINCH)

    def cells(self):
        with self.lock:
            return [[self.screen.buffer[y][x] for x in range(self.cols)] for y in range(self.rows)]

    def text(self):
        with self.lock:
            return "\n".join(self.screen.display)

    def wait(self, value, timeout=15):
        until = time.monotonic() + timeout
        while time.monotonic() < until:
            screen = self.text()
            if (value(screen) if callable(value) else value in screen):
                return
            if self.process.poll() is not None:
                break
            time.sleep(.05)
        raise AssertionError(f"{self.home.name} did not show {value!r}: {self.text()}")

    def send(self, value, delay=.4):
        os.write(self.master, value.encode())
        time.sleep(delay)

    def close(self):
        if self.process.poll() is None:
            self.send("\x03", 0)
            try:
                self.process.wait(timeout=4)
            except subprocess.TimeoutExpired:
                self.process.terminate()
                self.process.wait(timeout=3)
        self.stopped.set()
        self.reader.join(2)
        os.close(self.master)

    def __enter__(self):
        return self

    def __exit__(self, *_):
        self.close()
