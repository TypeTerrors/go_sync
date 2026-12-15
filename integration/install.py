#!/usr/bin/env python3
"""Check a real published DEB with APT in a disposable Linux container.

Download assets first with install.sh --download-only DIR (and --github-auth
while the repository is private). The curl fixture copies these verified release
files, so this tests real apt installation without copying credentials to Docker.
"""
import argparse
import json
from pathlib import Path
import subprocess
import tempfile

parser = argparse.ArgumentParser()
parser.add_argument("--packages", type=Path, required=True)
parser.add_argument("--tag", required=True)
parser.add_argument("--image", default="ubuntu:24.04",
                    choices=["ubuntu:24.04", "ubuntu:22.04", "ubuntu:20.04", "debian:12-slim"])
parser.add_argument("--expect-unmet-libc", action="store_true",
                    help="Require an ABI rejection before any package changes")
args = parser.parse_args()
repo = Path(__file__).resolve().parents[1]
root = Path(tempfile.mkdtemp(prefix="gosync-install-validation-"))
packages = args.packages.resolve()
assert list(packages.glob("*.deb")), "Download the native Debian package first"
(root / "curl").write_text("""#!/usr/bin/env python3
import pathlib, shutil, sys
args=sys.argv[1:]
assert args[-1].startswith('https://github.com/TypeTerrors/go_sync/releases/download/')
name=args[-1].split('/')[-1]
assert name.startswith('gosync-desktop-linux-') and '/' not in name
shutil.copyfile(pathlib.Path('/packages')/name, args[args.index('-o')+1])
""")
(root / "curl").chmod(0o755)
command = ["docker", "run", "--rm",
           "--mount", f"type=bind,src={repo / 'install.sh'},dst=/source/install.sh,readonly",
           "--mount", f"type=bind,src={root / 'curl'},dst=/fixture/curl,readonly",
           "--mount", f"type=bind,src={packages},dst=/packages,readonly", args.image,
           "bash", "-c", """set -euo pipefail
export DEBIAN_FRONTEND=noninteractive
apt-get update
apt-get install -y --no-install-recommends python3 procps shellcheck
shellcheck /source/install.sh
export PATH=/fixture:$PATH
if [ "$2" = reject ]; then
    sha256sum /var/lib/dpkg/status > /tmp/before
    if bash /source/install.sh --no-launch --version "$1" >/tmp/attempt 2>&1; then
        echo 'Unexpected install on an incompatible system'
        exit 1
    fi
    cat /tmp/attempt
    grep -F 'SHA-256 verified' /tmp/attempt
    grep -F 'Depends: libc6 (>= ' /tmp/attempt
    grep -F 'standalone Linux CLI' /tmp/attempt
    sha256sum -c /tmp/before
    echo 'PASS: libc6 dependency reported, package database unchanged'
    exit 0
fi
bash /source/install.sh --no-launch --version "$1"
test "$(dpkg-query -W -f='${Status}' gosync-desktop)" = 'install ok installed'
gosync --version | grep -F "$1"
gosync-desktop --version | grep -F "$1"
gosync --help >/dev/null
test ! -e /root/.config/gosync/default.yaml
test ! -e /root/.config/systemd/user/gosync.service
python3 -I -c 'import gi; gi.require_version("Gtk", "3.0"); gi.require_foreign("cairo"); from gi.repository import Gtk'
echo 'PASS: native Debian package, GTK dependencies, CLI and no service activation'
""", "installer-test", args.tag, "reject" if args.expect_unmet_libc else "install"]
result = subprocess.run(command, text=True, stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
(root / "install.log").write_text(result.stdout)
lines = [line for line in result.stdout.splitlines() if line.startswith("  ") and any(
    word in line for word in ["Detected ", "Release v_", "Downloading gosync-", "SHA-256", "Installing the desktop",
                             "Installed GoSync", "Next: open GoSync", "Synchronization starts"])]
trace = {"platform": args.image + " container", "release": args.tag,
         "command": "bash install.sh --no-launch --version " + args.tag,
         "download": "Published package mounted read-only without credentials in the container",
         "exit_code": result.returncode, "installer_output": lines}
(root / "trace.json").write_text(json.dumps(trace, indent=2) + "\n")
print(result.stdout[-5000:])
print("Evidence:", root)
if result.returncode:
    raise SystemExit(result.returncode)
