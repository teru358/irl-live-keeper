# irl-live-keeper details

[日本語](DETAILS.md) · [Back to README](README.en.md)

The first setup is in the [README](README.en.md). This file covers the details of the behavior, `config.yaml` settings, troubleshooting connections, and cautions.

- [Switching rules in detail](#switching-rules-in-detail)
- [Admin page](#admin-page)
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
- While OBS is switching scene collections, the app treats OBS as disconnected and refuses manual operations

### Use with other tools

Everyday scene control is expected to happen in IRL Link or OBS. If you switch to a camera scene while its connection is poor, the app sends OBS to standby, then returns to that scene after recovery. If you switched camera scenes in IRL Link or similar, the app returns to the scene that was in use before standby. To show a disrupted picture on purpose, turn automatic switching off.

### Fallback scenes per scene

By default there is one shared standby scene. You can set a different fallback scene for each scene, and you can chain three or more levels. Set them in "Fallback scenes" on the admin page's "Scene switching", or in `obs.scene_fallbacks` in `config.yaml` (see the table in [config.yaml](#configyaml)).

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
- The app records items it hid in `state/hidden.json`, under the same folder as `config.yaml`. If the app or OBS crashes, the next start uses this record to show those items again after connecting to OBS. Records are stored per connection (`obs.host` and `obs.port`) and scene collection name. Records for other connections or collections are left unchanged, and their count appears in the "Status" warnings. If `hidden.json` is damaged, the app shows a warning, starts with an empty record, and keeps the original file as `hidden.json.broken`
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

## Admin page

Open `http://127.0.0.1:8787/` in a browser on the same PC (the port is `admin.port`). There are five screens on the left (under "Menu" at the top on a phone).

| Screen | What you can do |
|---|---|
| Status | Connections (OK / LOW / DOWN and the bitrate of each camera), the OBS connection, standby, the MediaMTX state, and warnings. Start and stop streaming, manual standby ("Switch to standby", "Return"), switch OBS scenes, and "Show all hidden camera feeds" |
| Cameras | Add and remove cameras (1 to 8), names, what happens when the connection is poor (Standby / Hide), connection thresholds (shared settings and per-camera overrides), sender URLs and OBS URLs (RTMP / SRT switch and copying each part; passwords stay hidden until you click "Show") |
| Scene switching | Automatic switching on/off, the standby scene, fallback scenes, the scene at stream start, and the behavior in Studio Mode |
| Sources | The list of templates for OBS browser sources, creating and editing them (live preview), images and other files, and the OBS URL and size |
| Settings | Language, admin page, OBS, MediaMTX (RTMP and SRT switches, receiving ports, app name), logs, the small window, and more. When you save, the app shows a confirmation and restarts internally if needed. "Restart the app" is here too |

- The layout changes with the screen width, down to phone width. Switch the theme (auto, light, dark) at the top of the page (inside the menu at phone width). Choose the language in "Language" under "Settings" (see [Language](#language))
- "Cameras", "Scene switching", and "Settings" each keep their own unsaved draft. When you have unsaved changes, the menu shows "Unsaved"
- Adding or removing a camera restarts the app internally, so reception from all cameras stops briefly
- When the page cannot reach the app (it stopped or is restarting), a notice appears at the top of the page and the page reconnects automatically
- **Open on phone (QR):** "Open on phone" in the menu of the streaming PC's admin page lets you choose an address for the phone and creates a QR code. Scan it with the phone camera to log in to the admin page at that address (the QR works once, for 60 seconds; each address has its own login, valid for 7 days). It appears only on the admin page opened on the same PC. To use it, turn on "Allow LAN access" (`admin.lan`) in "Settings"

## Small window (Windows)

Starting `irl-live-keeper.exe` on Windows shows a small window. It shows connections (OK / LOW / DOWN and the bitrate), OBS (connection, streaming, current scene), standby, and the MediaMTX state in a few lines, with "Open admin page" and "Quit" buttons. Choose what closing the window does in "When the window is closed" under "Settings". If an error occurs, the window shows guidance and a retry button.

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
| `obs.standby_scene` | empty (not chosen) | The standby scene shown while the connection is poor. Choose it from the OBS scenes on the admin page's "Scene switching". While empty, automatic switching to standby and manual standby do not work, and a warning appears on "Status" |
| `obs.scene_fallbacks` | empty | Per-scene fallback list (`scene`: original scene, `fallback`: fallback scene). Scenes not listed fall back to `obs.standby_scene`. If `fallback` names another row's `scene`, you can chain three or more levels (you may also write `standby_scene` explicitly as `fallback`). Each `scene` may appear only once, loops are not allowed, and the standby scene cannot be a `scene`. Names must match OBS exactly, including leading and trailing spaces; update them after renaming scenes in OBS. When you change and save `standby_scene`, a warning appears if the old standby scene name is still in this list (that name stays as a normal scene) |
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

## Development

```sh
go test -race ./...
```

Design documents are in `docs/superpowers/specs/`, and task lists are in `docs/superpowers/plans/`.

Build release packages (zip and tar.gz) in `dist/` with `scripts/release.sh <version>` (for example, `scripts/release.sh v0.1.0-alpha.2`). The version is embedded at build time with `-ldflags "-X github.com/teru358/irl-live-keeper/internal/version.Version=<version>"` (a plain `go build` gives `dev`). The bundled official MediaMTX release is checked against the SHA-256 in `THIRD_PARTY_NOTICES.md` before it is included. Collect the licenses of MediaMTX's and this app's dependencies into `licenses/` with `go run ./tools/mediamtx-licenses` (MediaMTX side) and `go run ./tools/mediamtx-licenses -self` (this app). In the release, the full texts in `licenses/` are combined into one `THIRD_PARTY_LICENSES.txt`.
