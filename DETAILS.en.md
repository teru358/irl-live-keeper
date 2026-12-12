# irl-live-keeper details

[日本語](DETAILS.md) · [Back to README](README.en.md)

The first setup is in the [README](README.en.md). This file covers the details of the behavior, `config.yaml` settings, troubleshooting connections, and cautions.

- [Switching rules in detail](#switching-rules-in-detail)
- [The scene collection and following renames](#the-scene-collection-and-following-renames)
- [Admin page](#admin-page)
- [Notices (the bell)](#notices-the-bell)
- [Small window (Windows)](#small-window-windows)
- [Sources](#sources)
- [Open the admin page from outside (Tailscale)](#open-the-admin-page-from-outside-tailscale)
- [Sending from outside](#sending-from-outside)
- [Using a relay PC on the LAN](#using-a-relay-pc-on-the-lan)
- [Keep it running on Linux (systemd)](#keep-it-running-on-linux-systemd)
- [config.yaml](#configyaml)
- [Troubleshooting connections](#troubleshooting-connections)
- [Cautions](#cautions)
- [Development](#development)

## Switching rules in detail

### Connection states

- **OK** means the connection is stable. **LOW** means it is unstable (not cut, but slow); this is a warning stage and does not cause standby yet. **DOWN** means LOW lasted, or reception stopped, and standby follows
- LOW and recovery are decided by the average rate over a few seconds (`switch.average_sec`, 3 seconds by default), so the state rarely flickers around a threshold
- Defaults: LOW when the average is below 800 kbps, DOWN when LOW lasts 5 seconds, DOWN when reception stops for 2 seconds. From DOWN, the camera recovers when the average stays at 1500 kbps or more for 10 seconds (`switch` in [config.yaml](#configyaml))
- The connection is judged per camera. The thresholds are the shared `switch` values with the camera's own `switch` overrides applied

### When the app switches

- Automatic switching works only **while OBS is streaming** and automatic switching is on (`switch.auto_enabled`)
- **Whether to switch to standby depends only on the scene currently shown.** If any camera shown in that scene becomes DOWN, the app switches to the standby scene (LOW alone does not switch). When all cameras shown there recover (after `recover_sec`), it returns to the original scene. If one scene shows two cameras, either one going down causes standby
- The app finds which cameras appear in which scenes from the scene contents in OBS (whether a camera's media source is in the scene, including nested scenes and groups). Items you hid by hand in OBS are not used for that scene
- **Cameras not used today:** If a camera that appears only in other scenes is DOWN, nothing happens. If you keep a hand camera in its own scene, switching to that scene shows standby until the hand camera arrives, then returns to the hand camera scene automatically once it is OK. To shorten the wait, override `recover_sec` for that camera only. When going back, switch to the main scene first, then stop the hand camera
- While OBS is switching scene collections, the app treats OBS as disconnected and refuses manual operations. How it works only inside the configured collection is in [The scene collection and following renames](#the-scene-collection-and-following-renames)

### Use with other tools

Everyday scene control is expected to happen in IRL Link or OBS. If you switch to a camera scene while its connection is poor, the app sends OBS to standby, then returns to that scene after recovery. If you switched camera scenes in IRL Link or similar, the app returns to the scene that was in use before standby. To show a disrupted picture on purpose, turn automatic switching off.

### Fallback scenes per scene

By default there is one shared standby scene. You can set a different fallback scene for each scene, and you can chain three or more levels. Set them in "Fallback scenes" on the admin page's "Scene switching", or in `obs.scene_fallbacks` in `config.yaml` (see the table in [config.yaml](#configyaml)). When you rename a scene in OBS, the name in the settings is fixed automatically too ([When you rename a scene in OBS](#when-you-rename-a-scene-in-obs)).

### Manual standby

"Manual standby" on the admin page's "Status" screen has two buttons:

- **Switch to standby:** Remembers the current scene as the return target and switches to the standby scene. The app does not return automatically, even when the connection recovers
- **Return:** Returns to the remembered scene

### Scene at stream start

Optional, off by default. When streaming starts, the app switches to a chosen scene, such as a starting screen (`on_stream_start`; on the admin page's "Scene switching").

### Hiding only one camera (`on_bad: hide`)

If you set a camera's "When the connection is poor" to "Hide" (`on_bad: hide`), the app does not switch to standby. Instead, it hides that camera's source (the OBS item) only while streaming. When the camera becomes OK (after `recover_sec`), the app shows it again.

- The app hides the source while streaming, while automatic switching is on, and while that camera is DOWN (not while it is only LOW). It hides that camera's items in every OBS scene, including nested scenes and groups. Stopping the stream, setting `switch.auto_enabled` to false, or changing `on_bad` to `standby` shows them again
- If hiding would leave no camera visible in the current scene, the app switches to the standby scene first instead of hiding, so the stream never shows an empty screen
- The app does not touch items that a person hid or showed in OBS. If a person shows a camera again, the app does not hide it again until that camera next becomes OK or the stream stops
- The app records items it hid in `state/hidden.json`, under the same folder as `config.yaml`. If the app or OBS crashes, the next start uses this record to show those items again after connecting to OBS. Records are stored per connection (`obs.host` and `obs.port`) and scene collection name. Records for other connections or collections are left unchanged, and their count appears in the "Status" warnings ([Hidden camera feeds stay hidden](#hidden-camera-feeds-stay-hidden)). If `hidden.json` is damaged, the app shows a warning, starts with an empty record, and keeps the original file as `hidden.json.broken`
- When the app exits (Ctrl+C, a termination signal, or closing the Windows console), it first shows the items it hid, waiting up to 2 seconds. If OBS is not connected, it only keeps the record
- **Show all hidden camera feeds:** An escape route for rare failures that leave items hidden (OBS freezing, the app crashing, and so on). Run it with the button on the admin page's "Status" screen. It shows every hidden camera item, including ones hidden by hand. The API is `POST /api/cameras/show-all` (like the other POST requests, it needs the `X-IRL-Live-Keeper: 1` header; it returns 503 when OBS is not connected)
- If OBS does not respond to a hide or show request within 5 seconds, OBS may apply the hide later. The app keeps such items as "pending" in `hidden.json`, and treats a later hide as its own so it can show the item again. If an item still remains hidden, use "Show all hidden camera feeds"

### Studio Mode

Studio Mode is not recommended for outdoor streams. You cannot operate OBS from outdoors, and in Studio Mode hiding either does not take effect or depends on an OBS setting.

With OBS defaults ("Duplicate Scene" on), hiding an item in the program scene during Studio Mode does not affect the stream until the next scene transition. The app cannot read this setting from OBS, so you choose how `hide` cameras behave during Studio Mode with `obs.studio_mode_hide` ("Studio Mode behavior" on the admin page's "Scene switching").

- `standby` (default): switches to the standby scene instead of hiding. This is safe
- `ignore`: does nothing. A disrupted picture may appear. Items the app has already hidden are not shown again just because Studio Mode was turned on. They are shown again, even during Studio Mode, when the camera becomes OK, the stream stops, `switch.auto_enabled` is set to false, or `on_bad` is changed to `standby`
- `hide`: hides. Choose this only if "Duplicate Scene" is turned off in OBS

When Studio Mode is off, every value gives the normal hide behavior. While Studio Mode is on, the "Status" warnings show the current behavior (switching to standby, paused, or hiding). When Studio Mode is turned off, OBS briefly sets the program to the preview scene, then restores it. The app ignores this brief switch and does not treat it as a person's switch, so the standby owner and return target are kept.

## The scene collection and following renames

### Choosing the scene collection

- The app switches scenes and hides and shows camera video only inside the one OBS scene collection you choose in the settings (`obs.scene_collection`). This keeps it from making unexpected switches, or hiding and showing video, in another collection that has scenes with the same names
- You choose it in the first-time guide (at the top of the "Status" screen; the steps are in the [README](README.en.md#2-connect-to-obs)), or in "Scene collection" in the "OBS" group of "Settings". In "Settings", you pick from the list of OBS collections when OBS is connected, and type a name when it is not. You can also leave it empty ("Not set"). It takes effect as soon as you save
- The collection name is compared with the name OBS returns, exactly, including upper and lower case. Leading and trailing spaces are part of the name (up to 256 characters)
- There are five states. They appear in the warnings on "Status" and in `obs.collection_state` of `GET /api/status`. Rows higher in the table are checked first

| State | `collection_state` | Condition | What the app does |
|---|---|---|---|
| Old OBS | `legacy` | OBS is older than 30.1.0 | The collection is not checked. Automatic switching is stopped by the version check |
| Not set | `unset` | The configured collection is empty | Stops |
| Not connected | `offline` | A collection is set, but OBS is not connected (including while OBS is switching collections) | Sends nothing. Checks when it connects |
| Match | `match` | OBS's current collection is the same as the setting | Works normally |
| Mismatch | `mismatch` | OBS's current collection differs from the setting | Stops |

- Below, **Not set** and **Mismatch** are called the "stopped states". If OBS is connected but the app cannot read the current collection name, it is treated like a mismatch when a collection is set, and "Cannot read the OBS scene collection name. Automatic switching is paused." appears
- When you rename the collection itself in OBS, the app reaches a mismatch the next time it reads the collection name (on reconnecting if OBS reports it as a disconnect, otherwise at the 30-second re-read)
- **Warnings in the stopped states:**
  - Not set: "Select an OBS scene collection. Automatic switching is paused until you select one." appears at the top of "Status" and at the top of the small window, more prominent than other warnings
  - Mismatch: "OBS is using scene collection "…". The configured collection is "…". Automatic switching is paused." appears in the same places. The warning on the "Status" screen has two buttons (the small window does not). Each opens a confirmation window
    - "Switch OBS back to "(the configured collection)"": switches the OBS scene collection to the configured one. OBS reloads its scenes, so the picture on the stream changes (while streaming, the text in the window turns red). If OBS does not have the configured collection, "OBS has no scene collection named "…"." appears
    - "Change the configured collection to "(OBS's current collection)"": changes `obs.scene_collection` to OBS's current collection and saves it. Settings such as the standby scene keep their names and connect by name to the scenes of the new collection. Names that are not found become warnings
- When the configured collection changes (with the "Change the configured collection" button, the first-time guide, or "Settings"; "Switch OBS back" does not change the configured target and does not discard them; also when you change `obs.host` or `obs.port`), the app discards all the rename-following records (`state/scene-ids.json`) and records again by name for the new target. This keeps old records from causing an unexpected rename. The record of hidden camera feeds (`state/hidden.json`) is left untouched

### What stops in a stopped state

In the stopped states (Not set, Mismatch), the app does not do the following.

| What stops | Details |
|---|---|
| Automatic scene switching | Sending to standby and returning, and the switch at stream start |
| Manual standby | "Switch to standby" and "Return" (the API refuses) |
| Hiding and showing camera video | The `on_bad: hide` behavior, and restarting media sources when returning |
| "Show all hidden camera feeds" | The API refuses |
| Showing hidden items when the app exits | Not sent. The record stays, and the items are shown again by the normal decision once the app works again |
| Choosing an OBS scene from the admin page | The API refuses |
| Media source watching and URL rewriting | The OBS media source settings are not re-applied. URL rewriting is retried when the app works again or at the next connection |
| Following renames | The settings are not rewritten (below) |
| The "Cameras", "Scene switching", and "Sources" screens | They are grayed out and cannot be opened, and a reason is shown. A screen that was open drops its unsaved draft and moves to "Status", which shows "The scene collection state changed, so your unsaved edits were discarded." once. API calls that change the Cameras and Scene switching settings, and write to Sources (create, save, delete, and so on), are refused with `collection.locked` (409). Reading and previewing sources still work |

Things that continue in a stopped state: receiving from cameras, judging and showing the connection state, showing the OBS state, warnings and notices, browser source pages, the start and stop streaming buttons, the "Switch OBS back" button, and saving in "Settings". You can start and stop streaming in a stopped state, but the switch at stream start does not happen, and does not happen later after the app starts working again.

- When the app enters a stopped state, the standby it remembers (automatic or manual) and its return target are cleared. When it starts working again, it decides from the current state of OBS
- While not connected, and while connected to an old OBS, it is not a stopped state. You can open the "Cameras", "Scene switching", and "Sources" screens
- If you type a name by hand in "Scene collection" under "Settings" while it is not set, the three screens open even before OBS connects. Normally, choose it in the first-time guide

### Hidden camera feeds stay hidden

- If the app has hidden camera video (`on_bad: hide`) when it enters a stopped state, **it stays hidden**. The app does not show it again while it is in a stopped state
- The record of hidden items is in `state/hidden.json`, per connection (`obs.host`, `obs.port`) and per scene collection name. When the app works again in the same collection, the items are shown by the normal decision
- **When you switch collections:** If you switch OBS to another collection, the video hidden in the earlier collection stays hidden. Show it in OBS, or switch back to the original collection. "Status" warns "N hidden item records remain for another OBS or scene collection. They will be restored when it is connected."
- **When you rename the collection:** If you rename the collection in OBS and then use "Change the configured collection to "…"" for the new name, the record of hidden items stays under the old name (it is not moved to the new name, so that it is never moved by mistake when you duplicate a collection). In this case, after the app works again, press "Show all hidden camera feeds" on "Status", or show the items in OBS

### When you rename a scene in OBS

When you rename a scene in OBS, the name in the settings (`config.yaml`) is fixed automatically. The names that are fixed are these three.

- The standby scene (`obs.standby_scene`)
- Both sides of the fallback scenes per scene (`scene` and `fallback` of `obs.scene_fallbacks`)
- The scene at stream start (`on_stream_start.scene`; followed even when the switch at stream start is off)

- **How it works:** An OBS scene has an ID (UUID) that does not change when it is renamed. The app remembers the scene names in the settings together with the UUIDs of those scenes, in `state/scene-ids.json` (under the same folder as `config.yaml`; it is not shown on the admin page or in `config.yaml`). When it re-reads the OBS scene list (when OBS reports a change, or every 30 seconds), if the scene with a remembered UUID has a new name, the app rewrites the name in the settings
- **Renames made while the app is stopped are followed too.** They are fixed the next time the app starts and connects to OBS
- Renames are followed only while the collection is a **Match**. In a stopped state, the app could look up scenes in a different collection, so it does not
- The rewritten settings keep their comments and order. `state/config.yaml.bak` (the version before saving) is not updated by this rewrite, so that it keeps the version from before a person's save
- The bell shows "The scene "A" was renamed to "B", so the settings were updated."
- The app uses a remembered name only for an item whose value in the settings is the same as the remembered name. If you chose another scene in the settings, or edited `config.yaml` by hand, so that the value differs from the remembered name, the app discards that memory and looks the name up again
- OBS cannot create two scenes with the same name in one collection (confirmed with OBS 33.0.2), so looking up by name finds the right scene
- **A scene that was deleted and recreated:** Its UUID changes, so a rename is not followed. If the remembered UUID is gone and another scene has the same name, the app links to that scene (notice: "The scene "A" was recreated, so it was linked to the new scene."). If there is no scene with that name either, the usual warning "The scene "A" is missing in OBS." appears
- **When it cannot be fixed:** If applying the renames would make the settings invalid (two names become the same, a fallback loop appears, and so on), the app applies none of them that time. The settings keep the old names, and the app keeps using the right scenes. "Status" and the bell show "The scene "A" was renamed, but the settings could not be fixed to match. Check the name in the settings." (when names overlap, the other name is shown too). Fix it on "Scene switching"
- Even while "Scene switching" is open, its fields change to the new names within a few seconds. Changes you have not saved are kept. However, if you were editing the same field (for fallback scenes, anywhere in the list), that change is discarded and a message tells you
- If a name changes while the save confirmation window is open, the save stops with "The settings were changed elsewhere." and writes nothing. The fields already show the new names, so check them and save again

### When the rename cannot be written to the settings

If the settings file cannot be written (the folder of `config.yaml` is not writable, a disk problem, and so on), "The scene rename could not be written to the settings file." appears on "Status" and in the bell. The program writes a temporary file in the same folder and then replaces the file, so when you fix it, check that the folder is writable, not only `config.yaml`.

- Behavior does not change while it cannot be written. The names in the settings stay old, but the app keeps using the renamed scenes through the remembered UUIDs. A standby that was entered automatically or by hand also continues as it is
- The app tries again every time it re-reads the OBS scene list (including every 30 seconds). When it succeeds, the warning disappears and the rename notice appears
- First fix the cause of the write failure (file permissions, for example)
- While it cannot be written, if you choose on "Scene switching" the same name as the old, pre-rename name, the value in the file does not change, so the app stays tied to the renamed scene through the remembered UUID. If you want to tie it to a **different, newly created scene with the same name**, first fix the write failure, or choose another name
- While applying a saved setting is not finished, the rewrite waits and happens after it finishes

### When you restore the previous version

When you restore from "The previous version" ("Restore and restart" after a failed start, and `irl-live-keeper --cli restore-backup`; see [The previous version](#the-previous-version)), the app discards `state/scene-ids.json` and looks names up again with the names in the restored settings.

- If the restored version has the names from before a rename, the scene you renamed in OBS shows the "missing in OBS" warning. Choose the current name again on "Scene switching"
- If the restored version has no `obs.scene_collection` (a backup from the alpha era, for example), the collection becomes "Not set". Choose it again
- Even if the records cannot be deleted, the restore itself succeeds. One line goes to the log or standard error
- The notices (`state/notices.json`) are not discarded

## Admin page

Open `http://127.0.0.1:8787/` in a browser on the same PC (the port is `admin.port`). There are five screens on the left (under "Menu" at the top on a phone).

| Screen | What you can do |
|---|---|
| Status | Connections (OK / LOW / DOWN and the bitrate of each camera), the OBS connection, standby, the MediaMTX state, and warnings (including the scene collection guide). Start and stop streaming, manual standby ("Switch to standby", "Return"), switch OBS scenes, and "Show all hidden camera feeds" |
| Cameras | Add and remove cameras (1 to 8), names, what happens when the connection is poor (Standby / Hide), connection thresholds (shared settings and per-camera overrides), sender URLs and OBS URLs (RTMP / SRT switch and copying each part; passwords stay hidden until you click "Show") |
| Scene switching | Automatic switching on/off, the standby scene, fallback scenes, the scene at stream start, and the behavior in Studio Mode |
| Sources | The list of templates for OBS browser sources, creating and editing them (live preview), images and other files, and the OBS URL and size |
| Settings | Language, admin page, OBS (host, port, password, scene collection), MediaMTX (RTMP and SRT switches, receiving ports, app name), logs, the small window, display in this browser (color), and more. When you save, the app shows a confirmation and restarts internally if needed. "Restart the app" is here too |

- The layout changes with the screen width, down to phone width. Switch the theme color (auto, light, dark) in "Color" under "Display in this browser", in the "Admin page" group of "Settings". It does not use the save button; it changes as soon as you press it, and is remembered in that browser only. Choose the language in "Language" under "Settings" (see [Language](#language))
- The bell at the top right of the top bar tells you about things that happened once and warnings that continue ([Notices (the bell)](#notices-the-bell)). While the scene collection is not set or differs from the setting, "Cameras", "Scene switching", and "Sources" are grayed out and cannot be opened
- "Cameras", "Scene switching", and "Settings" each keep their own unsaved draft. When you have unsaved changes, the menu shows "Unsaved"
- Adding or removing a camera restarts the app internally, so reception from all cameras stops briefly
- When the page cannot reach the app (it stopped or is restarting), a notice appears at the top of the page and the page reconnects automatically
- **Open on phone (QR):** "Open on phone" in the menu of the streaming PC's admin page lets you choose an address for the phone and creates a QR code. Scan it with the phone camera to log in to the admin page at that address (the QR works once, for 60 seconds; each address has its own login, valid for 7 days). It appears only on the admin page opened on the same PC. To use it, turn on "Allow LAN access" (`admin.lan`) in "Settings"

## Notices (the bell)

The bell at the top right of the admin page's top bar (to the right of the streaming indicator) tells you about things that happened once, and warnings that continue. It is shown in the bar at phone width too. It is not shown before you log in.

- **The number on the bell:** The number of new notices (up to 9, then "9+" from 10). With no new notices, there is no number. When a new notice arrives, the balloon does not open by itself and there is no sound
- **The balloon:** Click the bell to open it. Continuing states are on top, and events follow, newest first. Each entry has a "●" for new ones, the time, the text, and a link to the related screen ("Open Scene switching", "Open Settings"; no link is shown while that screen is closed by a stopped state). When there is nothing, it says "No notices". Close it by clicking outside, pressing Esc, or clicking the bell again
- **What it shows:**

| Kind | Contents | How it goes away |
|---|---|---|
| Events (once) | A rename was followed and the settings were fixed, a recreated scene was linked again, an app error | Up to 20. The oldest go first |
| Continuing states | Collection warnings (Not set, Mismatch), scene settings warnings (a scene missing in OBS, a name that cannot be tied to a scene, a rename the settings could not be fixed for, a rename that could not be written to the settings file) | Disappear when the condition is gone |

- "Status" still shows all warnings as before, including those not in the bell (media source warnings, Studio Mode warnings, and so on). Camera DOWN and recovery, and scene switches, are not in the bell
- **Read marks:** When you open the balloon, the notices listed at that moment are marked as read. The next time you open it, the "●" are gone. The read mark is kept once by the app, so it is the same in every browser and in the small window. There is no delete button
- **Continuing states:** While the condition continues, it is the same notice. Even if you restart OBS, or switch collections and come back, a scene settings warning you read does not come back as new. The collection mismatch warning goes away when the collection matches again, and if it mismatches again it is a new notice. For other conditions too, when one appears again after it went away, it is a new notice. While the app cannot judge a condition right now (for example, scene settings warnings during a mismatch, or while switching collections), it keeps the number and shows it neither in the balloon nor in the count
- **App errors:** The "Warnings" area at the top of "Status" shows them as before. The bell adds each as an entry in the error history (if the same error happens again in a row, it is combined into one entry and its time is updated; if it recurs after you have read it, it counts as a new notice). An error you opened in the bell also disappears from that area
- **Small window:** When there are new notices, it shows the count in one line, such as "Notices: 2". The Not set and Mismatch collection warnings are shown as text at the very top of the window, apart from the count
- **Saving:** The notice numbers and the read mark are saved to `state/notices.json` (under the same folder as `config.yaml`), at most once per second. They remain after you restart the app. When it cannot be written, "Cannot write the notice records (state/notices.json). Writes will be retried." appears. When it cannot be read, the app keeps the original file as `notices.json.broken` and starts empty
- **API:** `notices` (`latest`, `seen`, `unread`, `items`) in `GET /api/status`, and `POST /api/notices/seen` (`{"upto": number}`; the same authentication and header as the other admin API POSTs) to send the read mark

## Small window (Windows)

Starting `irl-live-keeper.exe` on Windows shows a small window. It shows connections (OK / LOW / DOWN and the bitrate), OBS (connection, streaming, current scene), standby, and the MediaMTX state in a few lines, with "Open admin page" and "Quit" buttons. Choose what closing the window does in "When the window is closed" under "Settings". If an error occurs, the window shows guidance and a retry button.

When there are new notices it shows the count in one line, such as "Notices: 2", and when the scene collection is not set or differs from the setting, it shows that warning at the very top of the window ([Notices (the bell)](#notices-the-bell)).

On Linux there is no window; the status appears in the console.

## Sources

This feature overlays the connection state (each camera's state, bitrate, stream elapsed time, and whether standby is active) on the stream by putting a URL in an OBS browser source.

1. On the admin page's "Sources", click "New source", enter a display name, and write the body. A new body starts with a `<style>` that sets the font, size, color, and shadow, and one line showing the bitrate. Insert values like `{cam1.kbps}`, and show text conditionally like `{if cam1.kbps < 800}Connection is unstable{end}`. You can check the live preview while editing
2. In "Simulate conditions", choose a camera and a condition (OK, LOW, DOWN, and so on) to switch the preview even when the real connection is not in that state. With two or more cameras, "All" at the top changes every camera at once. Turn on "Also show in OBS" to show the simulated condition in the OBS browser source too (not available while streaming)
3. Open "URL and more" on a card in the list to see the URL for the OBS browser source and the recommended width and height. In OBS, create a "Browser" source and enter that URL, width, and height
4. To add an image, drop it into the body field on the edit screen. It is inserted at the cursor (PNG, JPEG, GIF, WebP, AVIF, BMP, and SVG; up to 5 MiB per file and 100 MiB in total)

- The app chooses the name used in the URL, such as `source1` or `source2`. You can change it with "Rename" on the card. If you change it, also update the URL in the OBS browser source
- Templates are saved in `sources.yaml` (in the same folder as `config.yaml`), and files in `source-files/`
- Ready-to-use samples (connection state, standby notice, clock, connection warning bar, and bitrate) are in [`samples/README.en.md`](samples/README.en.md) as HTML bodies. How to write font names is there too

## Open the admin page from outside (Tailscale)

1. Install Tailscale on the streaming PC and the phone, and sign in with the same account
2. On the admin page, turn on "Allow LAN access" in the "Admin page" group of "Settings" and save. You can also set `admin.lan` to `true` in `config.yaml` and restart the app. The default `admin.port` is `8787`. This is also needed for the "Open on phone" QR code
3. On the phone's browser, open `http://<streaming PC's Tailscale address>:<admin.port>/` and log in with the username `admin` and the admin password. Set the password on the streaming PC first

Do not forward the admin page port on your router. Do not expose it directly to the internet. Tailscale VPN traffic is encrypted, but devices connected to the VPN can also show the admin password and change settings. Requests over the VPN are treated like requests from LAN devices, so `mediamtx.binary` and `log.dir` cannot be changed from there.

## Sending from outside

A phone outdoors cannot reach the streaming PC's LAN address. Replace the sender `<address>` with an address that reaches the streaming PC from outside. Choosing it in "Destination address (this PC)" at the top of the admin page's "Cameras" changes the sender URLs of all cameras below.

- **Router port forwarding:** On your router, forward only 1935/TCP (RTMP) and 8890/UDP (SRT) to the streaming PC. The address is your home connection's global address, or a name such as a DDNS name. To send to a name, write it in `stream.publish_host` in `config.yaml` (it is not on the admin page). It then appears first in "Destination address (this PC)" and is selected initially. If you changed the outside port on your router, write it in `stream.publish_rtmp_port` / `publish_srt_port`
- **VPN (Tailscale and others):** If the sending device is connected to the VPN, it can send to the streaming PC's VPN address
  - **A camera connected to a phone's tethering** (such as an action camera) does not go through the phone's VPN. The phone's VPN applies only to apps on the phone itself, so that camera cannot send to a VPN address. A streaming app on the phone itself can

The sender URLs contain the password unencrypted (see [Security](#security)).

## Using a relay PC on the LAN

- The basic layout is to put this app and MediaMTX on the same streaming PC as OBS. You can also put this app and MediaMTX on another PC on the LAN (a relay PC), with OBS on the streaming PC
- Settings in `config.yaml` (on the relay PC)
  - `obs.host`: the streaming PC's address (obs-websocket uses 4455)
  - `stream.obs_read_host`: the relay PC's LAN address (where OBS on the streaming PC reads RTSP; "OBS read address" in the admin page's "Settings")
- Firewall (allow only from the LAN on both)
  - Streaming PC: obs-websocket 4455/TCP
  - Relay PC: RTSP 8554/TCP
- LAN traffic is not encrypted. obs-websocket and OBS RTSP reads, including read credentials, can be intercepted on the LAN. Do not use this on a LAN with untrusted people
- Putting it on an external server, such as a VPS, is technically possible over a VPN such as Tailscale, but it is not officially supported. Do not expose it directly to the internet

## Keep it running on Linux (systemd)

By default, `config.yaml` and logs are created in the same folder as the executable. To use another folder, add `--dir <folder>`. Check the version with `./irl-live-keeper --version`.

To keep it running, you can register it as a systemd service. The bundled `irl-live-keeper.service` is a template (placeholders such as `{{EXECUTABLE}}` must be replaced; it cannot be used as is). Usually, register it with these commands:

- `irl-live-keeper service install`: register as a user service (default). To keep it running while logged out, run `loginctl enable-linger <user>`
- `sudo irl-live-keeper service install --system --run-as <user>`: register as a system service
- `irl-live-keeper service uninstall [--system]`: unregister

The command prints the `systemctl` steps after registration and the admin page URL.

## config.yaml

`config.yaml` is created on first start in the same folder as the app (or in the `--dir` folder on Linux). Most settings can be changed on the admin page. The `config.yaml` created on first start has no comments (comments you write by hand are kept when saving).

### Cameras (`cameras`)

```yaml
cameras:
  - id: cam1              # cam1 to cam8. Part of the URL path. Must be unique. Do not change it after creating it
    publish_pass: …       # Sender password. 8 or more letters, digits, _ or - (generated randomly when added on the admin page)
    name: Camera1         # Display name
    on_bad: standby       # When the connection is poor: standby (switch to the standby scene) / hide (hide this camera's source in OBS)
  - id: cam2
    publish_pass: …
    name: Sub camera
    on_bad: standby
    switch:               # Optional. Only the fields you write override the shared switch values for this camera
      fail_kbps: 400
      recover_kbps: 800
```

- When you add a camera on the admin page, it gets the first free number from cam1 to cam8, and a `publish_pass` is created. When adding one by hand, write a `publish_pass` (without it, the app does not start)
- Changing a camera's `id` changes its sender URL and OBS URL (the admin page does not allow changing `id` after creation). Changing `stream.app` does the same. Update the URLs in the phone app and in the OBS media source by hand
- The old settings `obs.media_source`, `obs.monitored_scenes`, and `stream.name` were removed. If they remain, startup fails with an error (media sources and scenes are found from OBS, and `stream.name` became the `id` in `cameras`)

### Main settings

| Setting | Default | Meaning |
|---|---|---|
| `switch.fail_kbps` / `low_sec` | 800 / 5 | LOW when the average rate is below this (not standby yet). After LOW lasts this many seconds, DOWN and switch to standby (per-camera overrides are possible with `cameras[].switch`) |
| `switch.recover_kbps` / `recover_sec` | 1500 / 10 | While DOWN, return to the stream scene after the average rate stays at or above this for this many seconds |
| `switch.down_sec` | 2 | Seconds without reception before DOWN and standby (brief gaps do not cause standby) |
| `switch.average_sec` | 3 | Seconds used for the average rate that decides LOW and recovery (1–10; not on the admin page, only in config.yaml) |
| `switch.auto_enabled` | `true` | Automatic switching on/off |
| `stream.publish_host` | empty | Host for sender URLs. If empty, the LAN address is detected automatically. Set it to send to a DNS name (your own domain or a DDNS name), or when the forwarding or tunnel address is fixed. It is not on the admin page; change it only in config.yaml. When set, it appears first in "Destination address (this PC)" on the Cameras page and is selected initially |
| `stream.app` | `live` | First level of the MediaMTX path (app name). The path becomes `live/<camera id>`. This is for apps that split the URL into "app name" and "key", such as Larix and IRL Pro. Set it to `""` for the earlier one-level path. Only ASCII letters, digits, `_`, and `-` are allowed (restart after changing) |
| `stream.obs_read_host` | empty | Host for OBS URLs. If empty, `127.0.0.1` (when the app is on the streaming PC). For a relay PC on the LAN, set the relay PC's LAN address |
| `stream.publish_rtmp_port` / `publish_srt_port` | `0` / `0` | RTMP and SRT ports shown in sender URLs. `0` means the same as the receiving ports (`mediamtx.rtmp_port` / `srt_port`; "RTMP receiving port" and "SRT receiving port" in the "MediaMTX" group of the admin page's "Settings"). Set the outside ports if your router forwards from different ports. It is not on the admin page; change it only in config.yaml |
| `mediamtx.rtmp_enabled` / `srt_enabled` | `true` / `true` | RTMP and SRT reception ([Stop reception for unused protocols](#stop-reception-for-unused-protocols)) |
| `mediamtx.binary` | empty | The MediaMTX executable. If empty, `mediamtx(.exe)` in the same folder as the app is used. The app writes the MediaMTX configuration file on every start |
| `admin.port` / `admin.lan` | `8787` / `false` | Admin API port, and whether it can be opened from the LAN/VPN. If false, it listens only on `127.0.0.1`. Set it to true to open it from another PC or a VPN |
| `language` | `auto` | UI language ([Language](#language)) |
| `obs.scene_collection` | empty (not set) | The name of the OBS scene collection that automatic switching works on. It is compared with the name OBS returns, exactly, including upper and lower case (up to 256 characters; leading and trailing spaces are part of the name). While empty, automatic switching and hiding and showing camera video are stopped. Choose it in the "OBS" group of the admin page's "Settings"; it takes effect immediately ([The scene collection and following renames](#the-scene-collection-and-following-renames)). A `config.yaml` without this setting is read as empty |
| `obs.standby_scene` | empty (not chosen) | The standby scene shown while the connection is poor. Choose it from the OBS scenes on the admin page's "Scene switching". While empty, automatic switching to standby and manual standby do not work, and a warning appears on "Status" |
| `obs.scene_fallbacks` | empty | Per-scene fallback list (`scene`: original scene, `fallback`: fallback scene). Scenes not listed fall back to `obs.standby_scene`. If `fallback` names another row's `scene`, you can chain three or more levels (you may also write `standby_scene` explicitly as `fallback`). Each `scene` may appear only once, loops are not allowed, and the standby scene cannot be a `scene`. Names must match OBS exactly, including leading and trailing spaces. When you rename a scene in OBS, the app rewrites the name automatically ([When you rename a scene in OBS](#when-you-rename-a-scene-in-obs)). When you change and save `standby_scene`, a warning appears if the old standby scene name is still in this list (that name stays as a normal scene) |
| `obs.studio_mode_hide` | `standby` | How `on_bad: hide` cameras behave while OBS Studio Mode is on ([Studio Mode](#studio-mode)) |
| `cameras` | one camera, `cam1` | Camera list (`id`, `name`, `on_bad`, and optional `switch`). See "Cameras" above |
| `on_stream_start.enabled` / `scene` | `false` / empty | Whether to switch scenes when streaming starts, and to which scene |
| `log.dir` / `keep_days` | `logs` / 14 | Log folder and number of days to keep logs |

For settings not listed here, see the admin page's "Settings".

### Stop reception for unused protocols

With `mediamtx.rtmp_enabled` and `mediamtx.srt_enabled` (the "MediaMTX" group of the admin page's "Settings"), you can stop RTMP or SRT reception separately. Both are true by default; at least one must be true. Ports for a stopped protocol are not opened, and no URLs are created for it. Stopping the unused one reduces the attack surface (a restart is needed to apply it). RTSP cannot be stopped because OBS reads video over it.

### The previous version

The previous version from before saving is kept as one copy in `state/config.yaml.bak` (in `state/` under the same folder as `config.yaml`). "Restore and restart" after a failed start and `irl-live-keeper --cli restore-backup` use this copy. A `config.yaml.bak` that an earlier version created next to `config.yaml` is moved to `state/` at startup.

## Language

`language` accepts `auto` (the default), `ja`, or `en`. You can also change it in "Language" under the admin page's "Settings". With `auto`, the small window and the startup output follow the OS language, and the admin page follows the browser language. Logs are always in English, regardless of this setting.

## Troubleshooting connections

### Where to look first

- **Warnings on the admin page's "Status":** Messages such as a missing OBS media source, an old URL, or no standby scene chosen
- **Logs:** `logs/irl-live-keeper-YYYY-MM-DD.log` (under the same folder as `config.yaml`; change it with `log.dir`). Logs are in English and include MediaMTX's lines. On Windows, to watch the logs as they are written, start `irl-live-keeper.exe --cli`

### The admin page does not open

- From the same PC, open `http://127.0.0.1:8787/` (`admin.port`)
- To open it from another device (LAN, VPN), "Allow LAN access" (`admin.lan`) must be on and the admin password must be set
- Check in the small window or the console that the app has not stopped

### OBS does not connect

- Check that OBS is running and the server is enabled in "Tools → WebSocket Server Settings"
- Check that the address, port, and password in the "OBS" group of the admin page's "Settings" match the OBS WebSocket server settings
- If OBS is older than 30.1.0, "OBS is too old. Automatic switching, hiding and showing are paused." appears. Update OBS

### The camera stays DOWN after the app sends (kbps is 0)

If sending reaches the app (MediaMTX) and is refused, the log shows a `camera send failed` line. `reason` tells you why.

| `reason` | Meaning | Fix |
|---|---|---|
| `auth` | Wrong username or password | Copy the URL or key again from "Destination" on "Cameras". Leave the RTMP "login" and "password" fields empty |
| `path` | The path (the `live/cam1` part) or the SRT stream ID format is wrong | Check the camera id and `stream.app` (`live`). In apps that split URL and key, compare the split with the [input examples in the README](README.en.md#input-examples-for-camera-apps) |
| `no_data` | Connected, but timed out before any video arrived | Check the app's sending settings. If it continues, try the other protocol (RTMP / SRT) |
| `no_tracks`, `video_not_set_up`, `audio_not_set_up`, `codec` | The video or audio format sent by the app does not work with MediaMTX | Change the video format (codec) in the app, or send with the other protocol |
| `lost` | Stopped arriving while sending | A connection drop outdoors. When the connection returns, check that the streaming app reconnects |
| `other` | Other reasons | `detail` on the same line has MediaMTX's reason |

If no `camera send failed` line appears at all, sending has not reached the streaming PC. Check the following:

- Whether the sender `<address>` is reachable from the sending device (the LAN address inside the LAN; outdoors, the port forwarding or VPN address; see [Sending from outside](#sending-from-outside))
- Whether router port forwarding and the streaming PC's firewall let 1935/TCP (RTMP) and 8890/UDP (SRT) through. Some routers also need a rule that allows incoming traffic (a packet filter) in addition to forwarding
- Whether reception for the protocol you use ("Enable RTMP", "Enable SRT") is on in the "MediaMTX" group of "Settings"
- Whether a tethered camera is sending to a VPN address (see [Sending from outside](#sending-from-outside))

When sending over SRT, the camera row on "Status" shows RTT and "Loss" (the percentage of retransmitted packets). `cameras[].srt` in the API's `GET /api/status` also shows the rate received at the SRT layer (`recv_mbps`). If `recv_mbps` is high enough but kbps is low, the app's sending format does not work with MediaMTX (for example, apps that do not declare video tracks at the start).

### "Status" shows OK, but OBS shows no video

Check whether the "Status" warnings show messages like these:

- **"The media source for … is missing in OBS."** There is no media source with that camera's OBS URL. Create one with the OBS URL on "Cameras"
- **"Media source "…" uses an old URL (…/cam1)."** This appears after upgrading from an earlier version (where the path was just `<camera id>`). Change the media source URL to `…/live/<camera id>`
- **"The OBS media source "…" has a URL for …, but its password differs from the current settings."** The password in the media source URL differs from the current read password. Copy the OBS URL from "Cameras" again
- **"The OBS media source "…" may not be receiving video."** Review the media source settings ([README step 5](README.en.md#5-create-media-sources-in-obs))

### Video is delayed or choppy

If OBS cannot read frames fast enough and MediaMTX discards video (3 or more times in 30 seconds), the "Status" warnings show "OBS cannot read all video from <camera name>." This is only a warning; it does not switch to standby, and it is not shown for a stopped camera. The log keeps showing MediaMTX's `reader is too slow, discarding N frames`.

- It may appear just after reconnecting and disappear after a while
- If it keeps appearing before a stream, lower the sending bitrate or resolution, and turn on "Use hardware decoding" in the media source if it is off (in a Windows check, this happened when two sources read one 720p30 camera). Two or more cameras increase the load further

### It does not switch automatically

- Is OBS streaming? (automatic switching works only while streaming)
- Is "Automatic switching" on in "Scene switching"?
- Is a scene collection chosen, and is it the same as the one OBS is using now? (If it is not set or differs, "Select an OBS scene collection. …" or "OBS is using scene collection "…". …" appears and automatic switching stops. See [The scene collection and following renames](#the-scene-collection-and-following-renames))
- Is a standby scene chosen? (if not, "No standby scene is selected." appears)
- Does the current scene contain that camera's media source? (cameras that appear only in other scenes are not judged)
- Is OBS 30.1.0 or later?

### MediaMTX does not start

- If "Cannot use the MediaMTX … port …" appears, another program (such as a previous instance of the app or MediaMTX) is using that port. Quit the earlier one, or change the port in the "MediaMTX" group of "Settings"
- Check that `mediamtx(.exe)` is in the same folder as the app (when `mediamtx.binary` is empty)

## Cautions

### Security

- Sending and reading both require a username and password (created randomly on first start)
- Forward only 1935/TCP and 8890/UDP on your router. Do not forward the admin API (default 8787), RTSP (8554), or the MediaMTX API (9997). Use a VPN to open the admin page from outside
- If you expose the admin API on the LAN, traffic is not encrypted (a warning is shown at startup)
- Passwords in SRT stream IDs and RTMP URLs are sent unencrypted

### Known limitations

- **This is an alpha release.** Configuration settings, admin page screens, and the API may change in later versions. Changes will be described in the release notes
- **Stream history does not exist yet.** Per-stream history, summaries, and graphs have been postponed (the design will be reviewed before building them)
- **The Windows exe is not signed.** SmartScreen may show a warning (see ["Windows" in the README](README.en.md#windows))
- If the OBS WebSocket connection opens but keeps failing before authentication completes (for example, OBS hangs and does not respond, or the connection drops during authentication), each reconnect leaves one small task (goroutine) behind in this app (hundreds per hour, several MB). This is a bug in the goobs library and has been reported upstream ([andreykaipov/goobs#277](https://github.com/andreykaipov/goobs/issues/277)). It does not happen when OBS is not running or when the password is wrong. If it is a concern, restart this app

### Going back to an older exe

When you go back to an exe from before the fixed scene collection (an alpha release), **put back the exe and the settings file from that time as a pair.**

- The `config.yaml` of this version contains the `obs.scene_collection` setting (the template created on first run also has `scene_collection: ""`). An older exe cannot read a settings file that has a setting it does not know, and does not start. A `config.yaml` from before the upgrade, without this setting, can be read by the older exe. Keep your `config.yaml` from before the upgrade
- `state/config.yaml.bak` (the version before saving) is replaced by the previous version on every save. From the save after the one that chose the collection, the backup also has this setting, and from then on the older exe cannot read the backup either
- An older exe does not read `state/scene-ids.json` and `state/notices.json`, which this version creates. You can leave them as they are. While you use the older exe there is no rename following and no bell. If you rename in OBS, the names in the settings no longer match and the "missing in OBS" warning appears (the same as before)
- When you upgrade to the new exe again, the app discards its memory for any item whose name in `state/scene-ids.json` differs from the name in the settings, and looks the name up again. It does not matter if you fixed the settings by hand while using the older exe
- `state/hidden.json` (the record of hidden camera feeds) has the same format as in the older exe and can be used as it is

## Development

```sh
go test -race ./...
```

Design documents are in `docs/superpowers/specs/`, and task lists are in `docs/superpowers/plans/`.

Build release packages (zip and tar.gz) in `dist/` with `scripts/release.sh <version>` (for example, `scripts/release.sh v0.1.0-alpha.3`). The version is embedded at build time with `-ldflags "-X github.com/teru358/irl-live-keeper/internal/version.Version=<version>"` (a plain `go build` gives `dev`). The bundled official MediaMTX release is checked against the SHA-256 in `THIRD_PARTY_NOTICES.md` before it is included. Collect the licenses of MediaMTX's and this app's dependencies into `licenses/` with `go run ./tools/mediamtx-licenses` (MediaMTX side) and `go run ./tools/mediamtx-licenses -self` (this app). In the release, the full texts in `licenses/` are combined into one `THIRD_PARTY_LICENSES.txt`.
