# Inspect transfers and control jobs

[All walkthroughs](README.md) · [GoSync](../../readme.md)

Select a title to jump to the steps. Each still opens its own animation.

- [Expand search and keep a progress bar](#c01)
- [Bring back the split view](#c02)
- [Expand the transfer tree](#c03)
- [Switch focus without submitting a search](#c04)
- [Read the peer sidebar](#c05)
- [Follow a relay and inspect its chunks](#c06)
- [Read file sizes and per-file verification](#c07)
- [Open a job from transfer history](#c08)
- [Switch jobs without leaving the tree](#c09)
- [Pause one job while another keeps going](#c10)
- [Resume after closing the terminal](#c11)
- [Retry after restoring a missing folder](#c12)
- [Cancel only the incoming copy](#c13)
- [Forget a job and keep the finished file](#c14)
- [Check the keyboard shortcuts](#c15)
- [Switch tools without losing your place](#c16)
- [Keep your selection in a smaller terminal](#c17)
- [Keep typing during an incoming transfer](#c18)
- [Recover when a relay disconnects](#c19)
- [Start a second download from the receiver](#c20)
- [Tell local completion from mirror completion](#c21)
- [Find a receiver from the Peers menu](#c22)
- [Check which peer you are using](#c23)
- [Open Sources from Settings](#c24)
- [Page through a long download history](#c25)
- [Download using the menu](#c26)
- [Stay online when work is unfinished](#c27)
- [Quit now and resume from a saved chunk](#c28)
- [Retry delivery from a completed local file](#c29)
- [Move a local file and keep the server copy](#c30)
- [Disconnect with another receiver still pending](#c31)
- [Recover when the service copy disappears](#c32)
- [Read an exit warning in a very small window](#c33)

<a id="c01"></a>

## Expand search and keep a progress bar

[Play 12 s GIF](../media/walkthroughs/c01.gif) · [Full-size still](../media/walkthroughs/c01.png)

Start with Spring Tide downloading and at least one paired receiver.

[![Expand search and keep a progress bar](../media/walkthroughs/c01.png)](../media/walkthroughs/c01.gif)

1. **Start** · Look for Coastline above the download of Spring Tide.
2. **↓** · Select Coastline After Dark without starting a new job.
3. **1** · Give the search results more rows. Keep progress below.
4. **Enter** · Read the result details without hiding the progress bar.
5. **Esc** · Return to the results with the same row selected.

Search has more room and the selected transfer remains visible.

<a id="c02"></a>

## Bring back the split view

[Play 14 s GIF](../media/walkthroughs/c02.gif) · [Full-size still](../media/walkthroughs/c02.png)

Start with Spring Tide downloading and at least one paired receiver.

[![Bring back the split view](../media/walkthroughs/c02.png)](../media/walkthroughs/c02.gif)

1. **Start** · Look for Coastline above the download of Spring Tide.
2. **↓** · Select Coastline After Dark without starting a new job.
3. **2** · Restore Split. The source and receiver appear below.
4. **Tab** · Switch focus to the tree without hiding the results.
5. **Watch** · Both devices have more verified chunks.
6. **Tab** · Return to your selected search result.

The selected search result and the current transfer are visible together.

<a id="c03"></a>

## Expand the transfer tree

[Play 16 s GIF](../media/walkthroughs/c03.gif) · [Full-size still](../media/walkthroughs/c03.png)

Start with Spring Tide downloading and at least one paired receiver.

[![Expand the transfer tree](../media/walkthroughs/c03.png)](../media/walkthroughs/c03.gif)

1. **Start** · Look for Coastline above the download of Spring Tide.
2. **↓** · Select Coastline After Dark without starting a new job.
3. **3** · Expand Transfers. The query stays on the top line.
4. **↓** · Highlight Studio to see its supplier.
5. **Enter** · Inspect the receiver’s chunk map.
6. **Esc** · Return to the expanded tree.
7. **2** · Restore the results and find the same selected title.

The tree expanded without clearing the search or changing its selection.

<a id="c04"></a>

## Switch focus without submitting a search

[Play 16 s GIF](../media/walkthroughs/c04.gif) · [Full-size still](../media/walkthroughs/c04.png)

Start with Spring Tide downloading and at least one paired receiver.

[![Switch focus without submitting a search](../media/walkthroughs/c04.png)](../media/walkthroughs/c04.gif)

1. **Start** · The search field is active. A transfer is running below.
2. **Type** · Leave the draft in the field.
3. **Esc** · Discard the draft without sending a search.
4. **Tab** · Focus the transfer tree. Read its shortcuts at the bottom.
5. **↓** · Highlight the copy on Studio.
6. **Tab** · Return focus to the upper pane.
7. **/** · Return to the search field to type a new query.

Esc canceled text entry. Switching between panes sent no request to the provider.

<a id="c05"></a>

## Read the peer sidebar

[Play 14 s GIF](../media/walkthroughs/c05.gif) · [Full-size still](../media/walkthroughs/c05.png)

Start with Spring Tide downloading and at least one paired receiver.

[![Read the peer sidebar](../media/walkthroughs/c05.png)](../media/walkthroughs/c05.gif)

1. **Start** · Atlas reaches Mini through Studio.
2. **b** · Open the sidebar. LAN marks a direct connection.
3. **3** · Read the same route in the expanded transfer tree.
4. **Offline** · Mini disconnects. Its last known progress stays visible.
5. **Online** · Mini reconnects through Studio.
6. **b** · Collapse the sidebar to give the tree more space.

The panel distinguished a direct connection, a relay and an offline receiver.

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

<a id="c08"></a>

## Open a job from transfer history

[Play 14 s GIF](../media/walkthroughs/c08.gif) · [Full-size still](../media/walkthroughs/c08.png)

[![Open a job from transfer history](../media/walkthroughs/c08.png)](../media/walkthroughs/c08.gif)

1. **Start** · The newest download is selected. Two jobs are active.
2. **j** · Open Jobs to compare size and local state.
3. **↓** · Choose Spring Tide. Its details appear below.
4. **Enter** · Open its tree. The counter now reads 2 of 2.
5. **j** · Reopen history. Your previous row stays selected.
6. **Esc** · Close history without switching to another download.

The selection stayed on Spring Tide across both visits to Jobs.

<a id="c09"></a>

## Switch jobs without leaving the tree

[Play 12 s GIF](../media/walkthroughs/c09.gif) · [Full-size still](../media/walkthroughs/c09.png)

[![Switch jobs without leaving the tree](../media/walkthroughs/c09.png)](../media/walkthroughs/c09.gif)

1. **Start** · Look for the query at the top and the job number below it.
2. **]** · Advance one job. Spring Tide is second.
3. **↓** · Select its receiver. Pause and Request move are still available.
4. **[** · Return to the previous download.
5. **2** · Restore the original matches above the selected transfer.

Both trees were available without issuing a second search.

<a id="c10"></a>

## Pause one job while another keeps going

[Play 14 s GIF](../media/walkthroughs/c10.gif) · [Full-size still](../media/walkthroughs/c10.png)

[![Pause one job while another keeps going](../media/walkthroughs/c10.png)](../media/walkthroughs/c10.gif)

1. **Start** · Select Northern Lights on the source device.
2. **p** · Pause only this job. Verified chunks remain in place.
3. **]** · Switch to Spring Tide and check its increasing total.
4. **j** · Compare the running and paused rows in Jobs.
5. **Esc** · Return to Spring Tide.
6. **[** · Northern Lights is still paused at its earlier position.

Spring Tide advanced on both devices while Northern Lights kept its partial copy.

<a id="c11"></a>

## Resume after closing the terminal

[Play 16 s GIF](../media/walkthroughs/c11.gif) · [Full-size still](../media/walkthroughs/c11.png)

[![Resume after closing the terminal](../media/walkthroughs/c11.png)](../media/walkthroughs/c11.gif)

1. **Start** · Begin with the job selected in Transfers.
2. **p** · Pause before leaving. The host stores your progress.
3. **Reopen** · After q, open GoSync again with gosync --mode=terminal.
4. **Esc** · Leave the search field.
5. **3** · Open Transfers and check the same file and byte count.
6. **p** · Resume this paused download.
7. **Ready** · Check the completed copy on Studio too.

The same process resumed the same job. Both devices verified the file.

<a id="c12"></a>

## Retry after restoring a missing folder

[Play 15 s GIF](../media/walkthroughs/c12.gif) · [Full-size still](../media/walkthroughs/c12.png)

This example temporarily disconnects the local Archive directory during a download.

[![Retry after restoring a missing folder](../media/walkthroughs/c12.png)](../media/walkthroughs/c12.gif)

1. **Start** · The selected job is saving its data in Archive.
2. **Wait** · If the folder disappears, look for Needs folder.
3. **j** · Open Jobs to read the storage error.
4. **Esc** · Return to Transfers after reconnecting the same folder.
5. **r** · Retry the same job. Leave the existing data in place.
6. **Ready** · Archive is available again. Both copies are ready.

Restoring the original folder allowed the same job to finish with matching hashes.

<a id="c13"></a>

## Cancel only the incoming copy

[Play 14 s GIF](../media/walkthroughs/c13.gif) · [Full-size still](../media/walkthroughs/c13.png)

On Studio select a partial, disposable download supplied by Atlas.

[![Cancel only the incoming copy](../media/walkthroughs/c13.png)](../media/walkthroughs/c13.gif)

1. **Studio** · Select the local receiving row in Transfers.
2. **c** · Check the filename and the warning about partial data.
3. **Esc** · Back out. The job is still present.
4. **c** · Reopen the confirmation for this copy.
5. **y** · Remove only this partial copy on Studio.
6. **Atlas** · The source finished. Studio did not publish a file.

Studio canceled the local copy. Atlas retained its verified download.

<a id="c14"></a>

## Forget a job and keep the finished file

[Play 12 s GIF](../media/walkthroughs/c14.gif) · [Full-size still](../media/walkthroughs/c14.png)

[![Forget a job and keep the finished file](../media/walkthroughs/c14.png)](../media/walkthroughs/c14.gif)

1. **Start** · Choose a completed job in Transfers.
2. **j** · Inspect the path in Jobs before removing the entry.
3. **x** · Check the name. Forget also stops sharing on this device.
4. **y** · Remove this local entry from the list.
5. **Run** · Check that the finished file is still on disk.

   ```sh
   ls -lh ~/Downloads/GoSync/Spring-Tide.bin
   ```


The job disappeared from local history and both published files still match.

<a id="c15"></a>

## Check the keyboard shortcuts

[Play 13 s GIF](../media/walkthroughs/c15.gif) · [Full-size still](../media/walkthroughs/c15.png)

Start with Spring Tide downloading and at least one paired receiver.

[![Check the keyboard shortcuts](../media/walkthroughs/c15.png)](../media/walkthroughs/c15.gif)

1. **Start** · Read the search shortcuts along the bottom.
2. **Tab** · Switch to Transfers for a different set of shortcuts.
3. **?** · Check keys for results, jobs, moves and destinations.
4. **Esc** · Return to the same focused pane.

Help closed without changing the selected transfer.

<a id="c16"></a>

## Switch tools without losing your place

[Play 16 s GIF](../media/walkthroughs/c16.gif) · [Full-size still](../media/walkthroughs/c16.png)

[![Switch tools without losing your place](../media/walkthroughs/c16.png)](../media/walkthroughs/c16.gif)

1. **Search** · Keep a partial search in Downloads.
2. **F2** · Open the menu from any screen.
3. **↓** · Highlight Folder Transfers.
4. **Enter** · The same peer also handles folder transfers.
5. **F2** · Open the menu again.
6. **1** · Jump back to Downloads. The query is still there.
7. **Enter** · Finish the search on the same device.

The draft survived the switch and returned two results.

<a id="c17"></a>

## Keep your selection in a smaller terminal

[Play 16 s GIF](../media/walkthroughs/c17.gif) · [Full-size still](../media/walkthroughs/c17.png)

Start with Spring Tide downloading and at least one paired receiver.

[![Keep your selection in a smaller terminal](../media/walkthroughs/c17.png)](../media/walkthroughs/c17.gif)

1. **Start** · Begin in Transfers at 96 columns and 28 rows.
2. **b** · Open the sidebar in the wider terminal.
3. **↓** · Select the receiving peer.
4. **80 × 24** · The sidebar folds. The selected copy stays visible.
5. **Enter** · Inspect the same peer at the compact width.
6. **Esc** · Close the detail view.
7. **96 × 28** · The sidebar returns with Studio still selected.

A real terminal resize kept the selection and restored the sidebar.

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

<a id="c19"></a>

## Recover when a relay disconnects

[Play 14 s GIF](../media/walkthroughs/c19.gif) · [Full-size still](../media/walkthroughs/c19.png)

Mini can initially reach only Studio. A direct route to Atlas becomes available later. Here it is added by address.

[![Recover when a relay disconnects](../media/walkthroughs/c19.png)](../media/walkthroughs/c19.gif)

1. **Mini** · Read Mini’s supplier under the tree. It is Studio.
2. **b** · Check the direct and relayed peers in the sidebar.
3. **Offline** · Studio disconnects. Mini waits with six verified chunks.
4. **Atlas** · A direct connection lets Mini continue from Atlas.
5. **Studio** · The relay comes back and catches up on its own.
6. **Ready** · All three devices have verified the same file.

Mini switched suppliers without restarting the source download. All three SHA-256 hashes match.

<a id="c20"></a>

## Start a second download from the receiver

[Play 18 s GIF](../media/walkthroughs/c20.gif) · [Full-size still](../media/walkthroughs/c20.png)

Atlas is sending Spring Tide to Studio. Both devices receive automatically.

[![Start a second download from the receiver](../media/walkthroughs/c20.png)](../media/walkthroughs/c20.gif)

1. **Studio** · This device already has an incoming copy of Spring Tide.
2. **Type** · Search for a second item on Studio.
3. **Enter** · Choose the first matching result.
4. **d** · Start Coastline here. Studio now supplies Atlas.
5. **3** · In the new tree Studio is at the top.
6. **]** · Spring Tide is still coming from Atlas.
7. **[** · Switch back to the download started on Studio.
8. **Ready** · Both jobs are verified on both computers.

Each device fetched its own download once and mirrored the other one.

<a id="c21"></a>

## Tell local completion from mirror completion

[Play 12 s GIF](../media/walkthroughs/c21.gif) · [Full-size still](../media/walkthroughs/c21.png)

Studio pauses its own copy while Atlas continues to download.

[![Tell local completion from mirror completion](../media/walkthroughs/c21.png)](../media/walkthroughs/c21.gif)

1. **Start** · Check the two rows for this download.
2. **↓** · Studio has paused. Its progress can fall behind Atlas.
3. **Atlas** · Local complete means Atlas is done. Studio still needs data.
4. **Studio** · After Studio resumes, check for All copies ready.

The source finished first. Both files matched once the receiver resumed.

<a id="c22"></a>

## Find a receiver from the Peers menu

[Play 16 s GIF](../media/walkthroughs/c22.gif) · [Full-size still](../media/walkthroughs/c22.png)

Start with Spring Tide downloading and at least one paired receiver.

[![Find a receiver from the Peers menu](../media/walkthroughs/c22.png)](../media/walkthroughs/c22.gif)

1. **Start** · Mini is receiving this download through Studio.
2. **F2** · Open the menu to find Peers.
3. **3** · Open Peers. Check Direct and Relayed beside each name.
4. **↓** · Choose Mini and check which file it is receiving.
5. **Enter** · Jump to Mini in the transfer tree.
6. **Enter** · Inspect its supplier and verified chunks.
7. **Esc** · Close the detail view and keep Mini selected.

The selected relay recipient opened directly on the right download.

<a id="c23"></a>

## Check which peer you are using

[Play 20 s GIF](../media/walkthroughs/c23.gif) · [Full-size still](../media/walkthroughs/c23.png)

[![Check which peer you are using](../media/walkthroughs/c23.png)](../media/walkthroughs/c23.gif)

1. **Start** · Begin on the paired device you want to inspect.
2. **F2** · Open the menu from the search field.
3. **4** · Open Settings. Start at Receiving.
4. **↑ × 2** · Move past Setup wizard to Connection details.
5. **Enter** · Check the device, discovery method and security.
6. **r** · Refresh the host information. Compare the PID and trust group.
7. **Esc** · Return to Settings with Connection details selected.
8. **Esc** · Return to the original search field.

The process ID in Connection details matched the running peer.

<a id="c24"></a>

## Open Sources from Settings

[Play 20 s GIF](../media/walkthroughs/c24.gif) · [Full-size still](../media/walkthroughs/c24.png)

[![Open Sources from Settings](../media/walkthroughs/c24.png)](../media/walkthroughs/c24.gif)

1. **Start** · Begin on the paired device you want to inspect.
2. **F2** · Open the menu from the search field.
3. **4** · Open Settings. Start at Receiving.
4. **↓** · Move down to Destinations.
5. **↓** · Select Search sources and check how many are enabled.
6. **Enter** · Open the source list. This example includes a custom feed.
7. **a** · Check every provider, including Studio Archive.
8. **Enter** · Save the list and check the new count in Settings.
9. **Esc** · Return to the search field.

All seven built-in sources and the example feed are enabled.

<a id="c25"></a>

## Page through a long download history

[Play 18 s GIF](../media/walkthroughs/c25.gif) · [Full-size still](../media/walkthroughs/c25.png)

This peer has 23 finished jobs. Leave text entry with Esc.

[![Page through a long download history](../media/walkthroughs/c25.png)](../media/walkthroughs/c25.gif)

1. **Start** · The newest job is selected on this device.
2. **j** · Open history and check the job count.
3. **Home** · Go to the first row.
4. **PgDn** · Move down one page.
5. **End** · Reach the oldest job.
6. **PgUp** · Return one page toward the newest job.
7. **Enter** · Inspect the highlighted job in Transfers.
8. **f** · Confirm the exact file path.

The opened transfer matched the selected history row. Paging left all files in place.

<a id="c26"></a>

## Download using the menu

[Play 20 s GIF](../media/walkthroughs/c26.gif) · [Full-size still](../media/walkthroughs/c26.png)

Atlas and Studio are connected. This example uses a private test catalog.

[![Download using the menu](../media/walkthroughs/c26.png)](../media/walkthroughs/c26.gif)

1. **Type** · Search for a title.
2. **Enter** · Check the selected result.
3. **F2** · Open the menu. Actions depend on the current screen.
4. **↓** · Move down to Folder Transfers.
5. **↓** · Move down to Peers.
6. **↓** · Move down to Settings.
7. **↓** · Highlight Download selection.
8. **Enter** · Start the download in the default inbox.
9. **Ready** · Both computers have a verified copy.

The menu and the d shortcut start the same download. Studio received chunks while Atlas was still downloading.

<a id="c27"></a>

## Stay online when work is unfinished

[Play 15 s GIF](../media/walkthroughs/c27.gif) · [Full-size still](../media/walkthroughs/c27.png)

Open Transfers during a download from a send-only terminal.

[![Stay online when work is unfinished](../media/walkthroughs/c27.png)](../media/walkthroughs/c27.gif)

1. **Start** · Studio has only part of the file.
2. **Ctrl+C** · Check the warning. Keep running is selected.
3. **↓** · Compare the option to save progress and leave.
4. **↑** · Go back to Keep running.
5. **Enter** · Continue sending the current file to Studio.
6. **Ready** · Studio confirmed its saved file. It’s safe to close.

Keep running returned to the same transfer. Escape also dismisses the warning.

<a id="c28"></a>

## Quit now and resume from a saved chunk

[Play 21 s GIF](../media/walkthroughs/c28.gif) · [Full-size still](../media/walkthroughs/c28.png)

A partial download is open in Transfers. Studio is still online.

[![Quit now and resume from a saved chunk](../media/walkthroughs/c28.png)](../media/walkthroughs/c28.gif)

1. **Start** · Atlas has received only part of Harbor.
2. **Ctrl+C** · Review the unfinished download.
3. **Tab** · Choose Quit and resume later.
4. **Enter** · Close the last terminal and keep its checkpoint.
5. **Run** · Reopen GoSync. The old job is paused.

   ```sh
   gosync
   ```

6. **Esc** · Leave the search field.
7. **3** · Open Transfers for Harbor.
8. **p** · Resume from the verified partial file.
9. **Ready** · Studio now has a verified copy.

The second request resumed from a verified offset. Both completed files match.

<a id="c29"></a>

## Retry delivery from a completed local file

[Play 23 s GIF](../media/walkthroughs/c29.gif) · [Full-size still](../media/walkthroughs/c29.png)

Studio uses Manual and has not accepted Waves yet. Keep the local file on Atlas.

[![Retry delivery from a completed local file](../media/walkthroughs/c29.png)](../media/walkthroughs/c29.gif)

1. **Check** · Atlas has finished. Studio has no verified copy yet.
2. **Ctrl+C** · Leaving now may interrupt the transfer to Studio.
3. **↓** · Choose Quit and resume later only if you need to leave.
4. **Enter** · Keep the local file so you can send it later.
5. **Run** · Studio has since accepted. Reopen GoSync on Atlas.

   ```sh
   gosync
   ```

6. **Esc** · Leave Search to navigate.
7. **3** · Select the completed local file in Transfers.
8. **F2** · Find Retry delivery under Actions.
9. **r** · Send the saved file to the original receiver.
10. **Ready** · Studio confirmed a verified copy.

Retry delivery reused the local file and its original target. Atlas fetched the source only once.

<a id="c30"></a>

## Move a local file and keep the server copy

[Play 14 s GIF](../media/walkthroughs/c30.gif) · [Full-size still](../media/walkthroughs/c30.png)

Use an ordinary download outside any synchronized folder. Check Studio’s verified copy before moving the file.

[![Move a local file and keep the server copy](../media/walkthroughs/c30.png)](../media/walkthroughs/c30.gif)

1. **Check** · Harbor is verified on Studio.
2. **Run** · In another shell on Atlas, locate the finished file.

   ```sh
   ls ~/Downloads/GoSync
   ```

3. **Run** · Move only the local file to a new name in your home folder.

   ```sh
   mv ~/Downloads/GoSync/Harbor.bin ~/Moved-Harbor.bin
   ```

4. **Return** · GoSync marks the old path Removed locally.
5. **↓** · Inspect Studio’s row on the server branch.
6. **Run** · On Studio, the original file is still present.

   ```sh
   ls ~/Downloads/GoSync
   ```


Moving or deleting a standalone download stays local. Permanent folder sync has separate deletion rules.

<a id="c31"></a>

## Disconnect with another receiver still pending

[Play 14 s GIF](../media/walkthroughs/c31.gif) · [Full-size still](../media/walkthroughs/c31.png)

Atlas is sending to two services. Studio has paused its copy. Leave Mini online to supply the rest.

[![Disconnect with another receiver still pending](../media/walkthroughs/c31.png)](../media/walkthroughs/c31.gif)

1. **Start** · Both services received chunks before the download finished.
2. **Check** · Verified on Mini is enough for a handoff.
3. **Ctrl+C** · Close Atlas. Mini still has a complete file.
4. **Switch** · Open Transfers on Studio. Its copy is still paused.
5. **p** · Resume the remaining chunks from Mini.
6. **Ready** · Studio has finished while Atlas is offline.

A confirmed service can continue the cascade. Safe to disconnect does not mean every receiver has finished.

<a id="c32"></a>

## Recover when the service copy disappears

[Play 13 s GIF](../media/walkthroughs/c32.gif) · [Full-size still](../media/walkthroughs/c32.png)

Studio’s saved file moves out of reach after handoff. Atlas still has the original download.

[![Recover when the service copy disappears](../media/walkthroughs/c32.png)](../media/walkthroughs/c32.gif)

1. **Start** · Studio has confirmed its copy.
2. **Ctrl+C** · Exit checks again. Studio can no longer verify the file.
3. **Shift+Tab** · Review Quit and resume later.
4. **Esc** · Stay online. Keep the local file on Atlas.
5. **Restore** · Restore the original file on Studio and wait for verification.

The last exit check asks the service for fresh proof. The warning cleared once the original copy was verified again.

<a id="c33"></a>

## Read an exit warning in a very small window

[Play 16 s GIF](../media/walkthroughs/c33.gif) · [Full-size still](../media/walkthroughs/c33.png)

This temporary sender is still working. The normal minimum size is 72 × 20 cells.

[![Read an exit warning in a very small window](../media/walkthroughs/c33.png)](../media/walkthroughs/c33.gif)

1. **Start** · Check the unfinished download before resizing.
2. **68 × 18** · Make more room to see the full transfer view.
3. **Ctrl+C** · At this width, read the short warning.
4. **Esc** · Stay online to continue the download.
5. **Ctrl+C** · Check again if you have to leave.
6. **q** · After q, confirm that the temporary peer stopped.

   ```sh
   gosync --status
   ```

7. **Return** · Reopen in a larger window. The checkpoint is paused.

In a narrow exit prompt, q confirms and Escape stays. In a full window choose a row and press Enter.
