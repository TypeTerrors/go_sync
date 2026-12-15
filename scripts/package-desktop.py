#!/usr/bin/env python3
"""Package already built native binaries. No installation or user-state changes."""
import json
import os
import pathlib
import plistlib
import shutil
import subprocess
import sys

from build_version import metadata, verify_binary
from package_notices import copy_notices

system, arch, staging = sys.argv[1:]
stage = pathlib.Path(staging)
build = metadata()
commit, epoch = build["commit"], build["epoch"]
for binary in ("gosync", "gosync-desktop"):
    verify_binary(stage / "bin" / binary, build, system, arch,
                  "GoSync Desktop" if binary == "gosync-desktop" else "GoSync")


def copy_build_info(destination):
    (destination / "build-info.json").write_text(json.dumps(build, indent=2, sort_keys=True) + "\n")


def copy_manuals(destination):
    subprocess.run([sys.executable, "docs/demo/offline.py", "--desktop", destination], check=True)


if system == "linux":
    package = stage / "package"
    if package.exists():
        shutil.rmtree(package)
    for directory in ["DEBIAN", "usr/lib/gosync", "usr/bin", "usr/share/applications",
                      "usr/share/icons/hicolor/512x512/apps", "usr/share/doc/gosync-desktop"]:
        (package / directory).mkdir(parents=True, exist_ok=True)
    for name in ["gosync", "gosync-desktop"]:
        shutil.copy2(stage / "bin" / name, package / "usr/lib/gosync" / name)
        (package / "usr/bin" / name).symlink_to("../lib/gosync/" + name)
    shutil.copy2("deploy/linux/gosync-desktop.desktop", package / "usr/share/applications")
    shutil.copy2("assets/icons/gosync.png", package / "usr/share/icons/hicolor/512x512/apps")
    copy_manuals(package / "usr/share/doc/gosync-desktop")
    shutil.copy2("LICENSE", package / "usr/share/doc/gosync-desktop/copyright")
    copy_notices(package / "usr/share/doc/gosync-desktop/third-party")
    copy_build_info(package / "usr/share/doc/gosync-desktop")
    # The CLI is static. Derive the tray's runtime ABI from its imported
    # symbols on each native builder. GTK and the external tools below are
    # invoked at runtime and therefore do not appear in the ELF dependencies.
    (stage / "debian").mkdir(exist_ok=True)
    (stage / "debian/control").write_text("Source: gosync\n\nPackage: gosync-desktop\nArchitecture: any\n")
    shlibs = subprocess.check_output(
        ["dpkg-shlibdeps", "-O", "package/usr/lib/gosync/gosync-desktop"], cwd=stage, text=True
    ).strip()
    key, _, libraries = shlibs.partition("=")
    if key != "shlibs:Depends" or not libraries or "\n" in libraries:
        raise SystemExit("Could not determine native library dependencies for gosync-desktop")
    version_prefix = "0.1.0" if build["release"] else "0.1.0~dev"
    (package / "DEBIAN/control").write_text(f"""Package: gosync-desktop
Version: {version_prefix}+git{epoch}.{commit[:12]}
Architecture: {arch}
X-GoSync-Release-Tag: {build["tag"]}
X-GoSync-Revision: {commit}
Maintainer: TypeTerrors
Section: net
Priority: optional
Depends: {libraries}, zenity, xdg-utils, systemd, python3, python3-gi, python3-gi-cairo, gir1.2-gtk-3.0, librsvg2-common
Recommends: gnome-shell-extension-appindicator, gnome-terminal | x-terminal-emulator
Homepage: https://github.com/TypeTerrors/go_sync
Description: GoSync desktop tray and synchronization daemon
 Native desktop controls for a per-user GoSync background service.
 Downloads, mirrors and transfers files across paired devices.
 Can also keep a selected folder synchronized on the local network.
""")
    # dpkg-deb uses this for the archive header and caps file mtimes.
    # Honor a caller's reproducible-build setting when one was supplied.
    env = os.environ.copy()
    env.setdefault("SOURCE_DATE_EPOCH", str(epoch))
    subprocess.run(["dpkg-deb", "--root-owner-group", "--build", str(package),
                    f"dist/gosync-desktop-linux-{arch}.deb"], check=True, env=env)
elif system == "darwin":
    from package_macos import package_app

    app = stage / "GoSync.app"
    if app.exists():
        shutil.rmtree(app)
    macos, resources = app / "Contents/MacOS", app / "Contents/Resources"
    macos.mkdir(parents=True)
    resources.mkdir()
    for name in ["gosync", "gosync-desktop"]:
        shutil.copy2(stage / "bin" / name, macos / name)
    with open("deploy/macos/Info.plist", "rb") as source:
        info = plistlib.load(source)
    # Three numeric components, rather than a timestamp exceeding Apple's
    # CFBundleVersion component lengths. Exact source identity is separate.
    count = build["count"]
    info["CFBundleVersion"] = f"{1 + count // 10000}.{(count // 100) % 100}.{count % 100}"
    info["GoSyncRevision"] = commit
    info["GoSyncReleaseTag"] = build["tag"]
    info["GoSyncSourceModified"] = build["dirty"]
    with (app / "Contents/Info.plist").open("wb") as destination:
        plistlib.dump(info, destination)
    iconset = stage / "GoSync.iconset"
    iconset.mkdir(exist_ok=True)
    for size in [16, 32, 128, 256, 512]:
        for scale in [1, 2]:
            name = f"icon_{size}x{size}" + ("@2x" if scale == 2 else "") + ".png"
            subprocess.run(["sips", "-z", str(size * scale), str(size * scale),
                            "assets/icons/gosync.png", "--out", str(iconset / name)], check=True,
                           stdout=subprocess.DEVNULL)
    subprocess.run(["iconutil", "-c", "icns", str(iconset), "-o", str(resources / "GoSync.icns")], check=True)
    shutil.copy2("LICENSE", resources / "LICENSE")
    copy_manuals(resources)
    copy_notices(resources / "third-party")
    copy_build_info(resources)
    # Ad-hoc signatures enable native execution; these are NOT Developer ID
    # signatures or notarization. Distribution signing is documented separately.
    for target in [macos / "gosync", macos / "gosync-desktop", app]:
        subprocess.run(["codesign", "--force", "--sign", "-", "--timestamp=none", str(target)], check=True)
    subprocess.run(["codesign", "--verify", "--deep", "--strict", str(app)], check=True)
    subprocess.run(["plutil", "-lint", str(app / "Contents/Info.plist")], check=True)
    package_app(app, pathlib.Path(f"dist/gosync-desktop-darwin-{arch}.zip"),
                os.getenv("SOURCE_DATE_EPOCH", epoch))
else:
    raise SystemExit("Unsupported platform: " + system)
