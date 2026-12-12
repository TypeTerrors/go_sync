# Find and start downloads

[All walkthroughs](README.md) · [GoSync](../../readme.md)

Select a title to jump to the steps. Each still opens its own animation.

- [Choose search sources](#b09)
- [Enable every search source](#b10)
- [Discard changes to search sources](#b11)
- [Paste a magnet and see what it contains](#b15)
- [Resolve a bare info hash](#b16)
- [Retry when metadata becomes available](#b21)

<a id="b09"></a>

## Choose search sources

[Play 16 s GIF](../media/walkthroughs/b09.gif) · [Full-size still](../media/walkthroughs/b09.png)

[![Choose search sources](../media/walkthroughs/b09.png)](../media/walkthroughs/b09.gif)

1. **Start** · Begin in the search field.
2. **Esc** · Leave text entry to use navigation keys.
3. **s** · Open the list of search sources.
4. **↓** · Highlight YTS.
5. **Space** · Uncheck YTS. Six sources are still enabled.
6. **Enter** · Save this selection for future searches.
7. **s** · Reopen the menu to confirm the saved selection.

The saved settings leave 6 of 7 built-in sources enabled.

<a id="b10"></a>

## Enable every search source

[Play 14 s GIF](../media/walkthroughs/b10.gif) · [Full-size still](../media/walkthroughs/b10.png)

[![Enable every search source](../media/walkthroughs/b10.png)](../media/walkthroughs/b10.gif)

1. **Start** · Begin in the search field.
2. **Esc** · Leave text entry to use navigation keys.
3. **s** · Open the list of search sources.
4. **a** · Enable all seven built-in sources.
5. **Enter** · Save this selection for future searches.
6. **s** · Reopen the menu to confirm the saved selection.

The saved settings leave 7 of 7 built-in sources enabled.

<a id="b11"></a>

## Discard changes to search sources

[Play 16 s GIF](../media/walkthroughs/b11.gif) · [Full-size still](../media/walkthroughs/b11.png)

[![Discard changes to search sources](../media/walkthroughs/b11.png)](../media/walkthroughs/b11.gif)

1. **Start** · Begin in the search field.
2. **Esc** · Leave text entry to use navigation keys.
3. **s** · Open the list of search sources.
4. **↓** · Highlight YTS.
5. **Space** · Uncheck YTS. Six sources are still enabled.
6. **Esc** · Return without applying the change.
7. **s** · Reopen the menu to confirm the saved selection.

The saved settings leave 7 of 7 built-in sources enabled.

<a id="b15"></a>

## Paste a magnet and see what it contains

[Play 14 s GIF](../media/walkthroughs/b15.gif) · [Full-size still](../media/walkthroughs/b15.png)

This demonstration uses a private swarm and original test files. A live hash needs a reachable peer with metadata.

[![Paste a magnet and see what it contains](../media/walkthroughs/b15.png)](../media/walkthroughs/b15.gif)

1. **Start** · Open the search field on the initiating device.
2. **Paste** · Paste a magnet without a display name.
3. **Enter** · GoSync looks for a peer with the file metadata.
4. **f** · Inspect the pending job while its title is unknown.
5. **Found** · The title, total size and nested file names came from a peer.
6. **Verified** · Read the final SHA-256 after all 30 files are complete.

Atlas resolved the title from metadata. Studio received all 30 matching files over GoSync.

<a id="b16"></a>

## Resolve a bare info hash

[Play 14 s GIF](../media/walkthroughs/b16.gif) · [Full-size still](../media/walkthroughs/b16.png)

This demonstration uses a private swarm and original test files. A live hash needs a reachable peer with metadata.

[![Resolve a bare info hash](../media/walkthroughs/b16.png)](../media/walkthroughs/b16.gif)

1. **Start** · Open the search field on the initiating device.
2. **Paste** · Paste only the 40 hexadecimal characters of the info hash.
3. **Enter** · GoSync looks for a peer with the file metadata.
4. **f** · Inspect the pending job while its title is unknown.
5. **Found** · The title, total size and nested file names came from a peer.
6. **Verified** · Read the final SHA-256 after all 30 files are complete.

Atlas resolved the title from metadata. Studio received all 30 matching files over GoSync.

<a id="b21"></a>

## Retry when metadata becomes available

[Play 19 s GIF](../media/walkthroughs/b21.gif) · [Full-size still](../media/walkthroughs/b21.png)

This demonstration uses a private swarm and original test files. A live hash needs a reachable peer with metadata.

[![Retry when metadata becomes available](../media/walkthroughs/b21.png)](../media/walkthroughs/b21.gif)

1. **Start** · Open the search field on the initiating device.
2. **Paste** · Paste only the 40 hexadecimal characters of the info hash.
3. **Enter** · GoSync looks for a peer with the file metadata.
4. **Timeout** · After three minutes without metadata the job can be retried.
5. **3** · Select Transfers when the seeder is back.
6. **r** · Retry the same job. Keep its original info hash.
7. **f** · Open the recovered list of files.
8. **Verified** · Read the final SHA-256 after all 30 files are complete.

Atlas resolved the title from metadata. Studio received all 30 matching files over GoSync.
