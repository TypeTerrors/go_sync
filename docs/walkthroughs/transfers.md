# Inspect transfers and control jobs

[All walkthroughs](README.md) · [GoSync](../../readme.md)

Select a title to jump to the steps. Each still opens its own animation.

- [Follow a relay and inspect its chunks](#c06)
- [Read file sizes and per-file verification](#c07)
- [Switch tools without losing your place](#c16)
- [Keep typing during an incoming transfer](#c18)

<a id="c06"></a>

## Follow a relay and inspect its chunks

[Play 20 s GIF](../media/walkthroughs/c06.gif) · [Full-size still](../media/walkthroughs/c06.png)

In this example Atlas can reach Studio. Mini is connected through Studio.

[![Follow a relay and inspect its chunks](../media/walkthroughs/c06.png)](../media/walkthroughs/c06.gif)

1. **Start** · Read the branches under the source in Split view.
2. **3** · Expand the transfer tree.
3. **↓** · Select Studio, the peer forwarding chunks to Mini.
4. **↓** · Follow the branch to the last receiver.
5. **Enter** · Inspect Mini’s current range of verified chunks.
6. **→** · Move right by 32 chunks. Empty cells still need data.
7. **←** · Return to the earlier range.
8. **Esc** · Return to the full file map and tree.
9. **Ready** · All three copies have finished verification.

Mini received data from Studio while Atlas was still downloading. All three files match.

<a id="c07"></a>

## Read file sizes and per-file verification

[Play 16 s GIF](../media/walkthroughs/c07.gif) · [Full-size still](../media/walkthroughs/c07.png)

This demonstration uses a private swarm and original test files. A live hash needs a reachable peer with metadata.

[![Read file sizes and per-file verification](../media/walkthroughs/c07.png)](../media/walkthroughs/c07.gif)

1. **Select** · Select a multi-file download in Transfers.
2. **f** · See the file list, sizes, save location and verified shares.
3. **↓** · Select the next file. The path appears below the table.
4. **PgDn** · Move down one page of files.
5. **End** · Jump to the final entry.
6. **Verified** · Read the final SHA-256 after all 30 files are complete.
7. **Esc** · Return to the tree of verified copies.

Both devices verified all 30 files. The list spans multiple pages.

<a id="c16"></a>

## Switch tools without losing your place

[Play 16 s GIF](../media/walkthroughs/c16.gif) · [Full-size still](../media/walkthroughs/c16.png)

[![Switch tools without losing your place](../media/walkthroughs/c16.png)](../media/walkthroughs/c16.gif)

1. **Search** · Keep a partial search in Downloads.
2. **F2** · Open Go to from any screen.
3. **↓** · Highlight Folder Transfers.
4. **Enter** · The same peer also handles folder transfers.
5. **F2** · Open Go to again.
6. **1** · Jump back to Downloads. The query is still there.
7. **Enter** · Finish the search on the same device.

The draft survived the switch and returned two results.

<a id="c18"></a>

## Keep typing during an incoming transfer

[Play 14 s GIF](../media/walkthroughs/c18.gif) · [Full-size still](../media/walkthroughs/c18.png)

[![Keep typing during an incoming transfer](../media/walkthroughs/c18.png)](../media/walkthroughs/c18.gif)

1. **Atlas** · Start with a paired peer and search focused.
2. **Type** · Leave the cursor at the end of the partial query.
3. **Studio** · Another device starts a download. Atlas receives it.
4. **Type** · Continue typing without refocusing the field.
5. **Enter** · Search while the job continues below.
6. **Ready** · Check both devices in the progress tree.

Both hashes match and the completed query has two results.
