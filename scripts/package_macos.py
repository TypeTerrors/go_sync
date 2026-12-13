"""Reproducible ZIP metadata for bundles produced by macOS ditto."""
import shutil
import subprocess
import tempfile
import time
from pathlib import Path
from zipfile import ZipFile, ZipInfo


def normalize_archive(source, output, epoch):
    # ZIP dates start in 1980. Use UTC, independent of the build machine.
    timestamp = time.gmtime(max(315532800, int(epoch)))[:6]
    with ZipFile(source) as original, ZipFile(output, "w") as archive:
        for item in sorted(original.infolist(), key=lambda entry: entry.filename):
            # Fresh headers omit ditto's per-entry access/modification times.
            # Keep the AppleDouble files, native modes and all signed bytes.
            entry = ZipInfo(item.filename, timestamp)
            entry.create_system = item.create_system
            entry.external_attr = item.external_attr
            entry.compress_type = item.compress_type
            with original.open(item) as src, archive.open(entry, "w") as dst:
                shutil.copyfileobj(src, dst)


def package_app(app, output, epoch):
    # ditto generates __MACOSX directories with the current time even when
    # the source tree has fixed timestamps. Normalize after collecting forks.
    with tempfile.TemporaryDirectory(dir=output.parent) as scratch:
        native = Path(scratch) / "native.zip"
        ready = Path(scratch) / "ready.zip"
        subprocess.run(["ditto", "-c", "-k", "--sequesterRsrc", "--keepParent",
                        str(app), str(native)], check=True)
        normalize_archive(native, ready, epoch)
        ready.replace(output)
