# GoSync walkthroughs

[Back to GoSync](../../readme.md) · [Installation](../INSTALLING.md) · [Desktop controls](../DESKTOP.md)

Choose any still to play its GIF. Each task also has text instructions and a result to check.

## Start here

1. **[Download a torrent here](startup.md#a32)** · Run `gosync` and paste a magnet or [search for a title](startup.md#a25).
2. **[Send a copy while downloading](startup.md#a33)** · Add a [background receiver](startup.md#a06) or use [Docker](../DOCKER.md). Choose an [approved folder](receiving.md#d41) from the origin.
3. **[Continue a project on another computer](folders.md#f94)** · [Set up private sync](../PROJECTS.md) for edits in either direction. Deletions travel too.
4. **[Back up and recover](maintenance-cli.md#f96)** · [Protect a backup](maintenance-cli.md#f98), [check and recover it](maintenance-cli.md#f99) or [restore one deleted file](folders.md#f95).

On fresh profiles, run `gosync --service` on the receivers and `gosync` on the sender. Open LAN needs no invitations. Use it only if you trust every connected LAN. To choose first, run [`gosync --setup`](startup.md#a36). See [Solo, Cascade and Folder Sync](../SETUP.md) or [play the F1 tour](startup.md#a30).

## Common tasks

| I want to… | Start here |
| --- | --- |
| Set up this device | [Solo](startup.md#a11) · [Cascade](startup.md#a36) · [Folder Sync](startup.md#a37) · [Join Folder Sync](startup.md#a38) · [Add a profile](startup.md#a39) |
| Switch profiles | [Use saved Cascade](startup.md#a41) · [Set the default](startup.md#a42) · [Open once](startup.md#a43) · [Stop & switch](startup.md#a47) |
| Deliver one job to two folders | [Choose receivers](receiving.md#d43) · [Review destination rows](receiving.md#d44) |
| Share controls by password | [YOLO receiver](startup.md#a44) · [Send-only laptop](startup.md#a46) · [Join from Terminal](startup.md#a45) · [Choose a parent folder](receiving.md#d52) · [Create an inbox](receiving.md#d53) |
| Give a device limited access | [Grant access](receiving.md#d45) · [Change receiving](receiving.md#d47) · [Choose an inbox](receiving.md#d48) · [Recover locally](../PEER_SETTINGS.md#recover-locally) |
| Use the menu | [Start a download](transfers.md#c26) · [Change receiving](receiving.md#d07) · [Choose sources](transfers.md#c24) |
| Send from a laptop | [First download](startup.md#a01) · [No receiver online](startup.md#a25) · [Return tomorrow](startup.md#a28) |
| Start a receiver | [Start in the background](startup.md#a06) · [Add a receiver mid-download](startup.md#a31) · [Automatic discovery](startup.md#a23) · [Use a shared phrase](startup.md#a24) |
| Choose a network | [Automatic LAN](startup.md#a23) · [Shared password](startup.md#a40) · [Choose a private LAN interface](startup.md#a34) · [Individual invitations](startup.md#a08) |
| Check what stays running | [Read the roles](startup.md#a29) · [Two terminals](startup.md#a27) · [Switch to a service](startup.md#a26) |
| Close the laptop | [Check delivery](transfers.md#c31) · [Keep running](transfers.md#c27) · [Move a local file](transfers.md#c30) |
| Continue later | [Resume](transfers.md#c28) · [Retry delivery](transfers.md#c29) · [Lost service copy](transfers.md#c32) |
| Understand catch-up | [Returning service](receiving.md#d39) · [New service](receiving.md#d40) |
| Paste a link or hash | [Magnet](search.md#b15) · [Info hash](search.md#b16) · [File URL](search.md#b17) |
| Find a file | [Receiver inbox](receiving.md#d04) · [Files in a job](transfers.md#c07) |
| Change where a copy ends up | [Choose a location](receiving.md#d14) · [Remember it](receiving.md#d23) · [Reset to inbox](receiving.md#d42) · [Change it during transfer](receiving.md#d16) |
| Fix a blocked transfer | [Disconnected drive](receiving.md#d19) · [Unavailable destination](receiving.md#d28) · [Retry](transfers.md#c12) |
| Follow a relay | [Inspect chunks](transfers.md#c06) · [See a relay disconnect](transfers.md#c19) |
| Mirror a folder written by another program | [Select folders](folders.md#f01) · [Finish and verify](folders.md#f07) |

## All guides

- [Start, pair and run in the background](startup.md)
- [Find and start downloads](search.md)
- [Inspect transfers and control jobs](transfers.md)
- [Receive files and choose destinations](receiving.md)
- [Use the tray and desktop settings](desktop.md)
- [Transfer a folder or keep a shared folder in sync](folders.md)

## Command line

- [Shell commands for downloading and mirroring](downloads-cli.md)
- [Shell commands for receiver storage](destinations-cli.md)
- [Shell commands for folder sessions](sessions-cli.md)
- [Shell commands for selecting and running peers](peers-cli.md)
- [Shell commands for setup, checks and recovery](maintenance-cli.md)
