# One peer across terminal and tray launches

The first regression used the original feature build `bed6d1c`. A burst of twelve simultaneous launches created competing child hosts that lost the state lock. With a stopped desktop configuration, the default Downloads command silently started an unrelated profile. Both cases now have repeatable regression checks.

## Automated evidence

On Ubuntu 24.04 ARM64 with Go 1.25.5, the following passed on 12 December 2026.

| Check | Observed result |
| --- | --- |
| Competing launches on one profile | One child host, one certificate identity and no competing lock errors |
| Missing, stopped and ambiguous legacy selections | No fallback identity. The explicit choice persisted. Inspection left a stopped peer stopped. |
| Tray first, terminal first, concurrent, background first | One PID and socket per scenario. The tray used its packaged companion CLI. |
| Real Ubuntu D-Bus menus | Search & Download opened a GNOME Terminal PTY connected to the selected test socket. Activity opened a GTK window. Quit Tray left each host running. |
| Atlas → Studio, Studio → Atlas, Atlas alone | Each job required one HTTP GET. Each host retained its PID, job ID and group. Each file had the expected SHA-256. |

The HTTP fixture held an 8 MiB file at 3 MiB until the receiver had verified at least 2 MiB. With both interfaces closed it allowed up to 6 MiB. Every participating device verified at least 5 MiB before either interface reopened. The terminal then opened the same job by ID. The test released the rest of the file and checked the published bytes against the fixture.

The display used Xvfb, Openbox and a private session bus. The peers were separate processes connected over loopback with disposable credentials and multicast disabled. This verifies real software behavior in isolation. Physical LAN testing, user login behavior and macOS interaction have separate checks.

## Reproduce

Use a full checkout with Go dependencies cached, Linux user namespaces and iproute2. The Python terminal harness uses pyte from [the recording dependencies](../demo/session-requirements.txt). The optional Ubuntu check uses system Python, PyGObject, pyte, GTK 3, GNOME Terminal, Zenity, xwininfo, ss, Xvfb, xauth and dbus-run-session.

The supplied CLI runs Atlas and controls both peers. The harness builds a test-only `gosynclab` companion for starting Studio on the same loopback network. The shipping CLI allows one host per computer. For checks with two shipping hosts in separate network namespaces, run [the setup suite](../demo/README.md).

```sh
out=$(mktemp -d)
go build -o "$out/gosync" ./cmd/server
docs/demo/isolated.sh python3 integration/peer_lab.py "$out/gosync"
docs/demo/isolated.sh python3 integration/peer_startup.py "$out/gosync"
docs/demo/isolated.sh python3 integration/peer_lifetime.py "$out/gosync"
go build -tags desktop -o "$out/gosync-desktop" ./cmd/tray
docs/demo/isolated.sh xvfb-run -a dbus-run-session -- \
  /usr/bin/python3 integration/peer_lifetime.py "$out/gosync" --ubuntu
```

The lifetime harness emits one JSON line per job with the test process, job and device IDs, byte thresholds, upstream request count and digest.
