# irl-live-keeper

[日本語](README.md)

A tool for outdoor live streaming (IRL). When the connection becomes unstable, it automatically switches OBS to a standby scene. When the connection recovers, it switches back.

It combines receiving video from phones and other devices (RTMP / SRT), feeding it into OBS, and automatic scene switching in one program. Extract the zip and run it. MediaMTX is included.

> **This is an alpha release (v0.1.0-alpha.3).** Reception, automatic switching, the admin page, and the small window (Windows) all work, but this is a test stage. Settings in the configuration files (`config.yaml`, `sources.yaml`), the admin page screens, and the API may change in later versions. Before a real stream, try it in your own environment first. Stream history (looking back at the connection record afterwards) does not exist yet.

This file covers what the tool does and the first setup. Details of the behavior, `config.yaml` settings, troubleshooting connections, and cautions are in [Details (DETAILS.en.md)](DETAILS.en.md).

## Features

- **Reception:** Receives video over both RTMP and SRT from phone streaming apps (Larix Broadcaster, IRL Pro, Moblin, and others) or OBS. Reception uses the bundled [MediaMTX](https://github.com/bluenviron/mediamtx)
- **Multiple cameras:** Receives 1 to 8 cameras (main, sub, hand camera, and so on) separately with one URL per camera, and judges the connection of each camera separately
- **Automatic switching:** While OBS is streaming and a scene showing camera video is on, switches to the standby scene when the connection becomes poor, and switches back when it recovers. The app finds which cameras appear in which scenes from the scene contents in OBS (you do not list them)
- **Use with other tools:** Everyday scene control is expected to happen in IRL Link or OBS. If you switch to a camera scene while its connection is poor, the app sends OBS to standby, then returns to that scene after recovery
- **Fallback scenes per scene, manual standby, a scene at stream start, and hiding only one camera** ([Details](DETAILS.en.md#switching-rules-in-detail))
- **A fixed scene collection, and following renames:** The app works only inside the OBS scene collection you choose in the settings, and stops in any other collection. When you rename a scene in OBS, the name in the settings is fixed automatically ([Details](DETAILS.en.md#the-scene-collection-and-following-renames))
- **Notices (the bell):** The bell at the top right of the admin page tells you about things such as a rename that was followed and scene collection warnings ([Details](DETAILS.en.md#notices-the-bell))
- **Admin page** (opens in a browser): five screens, "Status", "Cameras", "Scene switching", "Sources", and "Settings". It works at phone width, and you can choose the theme (light, dark) and the language (Japanese, English)
- **Sources (OBS browser sources):** Overlay the connection state and bitrate on the stream as text or images. Samples are in [`samples/README.en.md`](samples/README.en.md)
- **Open on phone (QR) and open from outside (Tailscale):** Open the streaming PC's admin page from a phone or from outdoors
- **Small window** (Windows): A window that shows the status in a few lines and opens the admin page. It appears at startup

## How it works, briefly

```
[Phone streaming app]
        │ RTMP :1935/TCP, SRT :8890/UDP
        ▼
[MediaMTX] (bundled; irl-live-keeper starts and monitors it) ── video (per camera) ──► [OBS media sources]
        │ received byte counts
        ▼
[irl-live-keeper] ── scene switching (obs-websocket) ──► [OBS]
```

irl-live-keeper calculates the bitrate of each camera every second from the bytes received by MediaMTX. On mobile networks, a connection can stay open while data stops flowing, so the app checks whether data is arriving rather than relying on disconnect notifications.

Each camera's connection has one of three states. The numbers are the defaults; you can change them on the admin page's "Cameras" screen.

| State | Meaning | What happens in OBS |
|---|---|---|
| OK | The connection is stable | Nothing |
| LOW | The 3-second average is below 800 kbps. Not cut, but unstable | Nothing yet (a warning stage) |
| DOWN | LOW lasted 5 seconds, or reception stopped for about 2 seconds | Switches to the standby scene |

While OBS is streaming, when any camera shown in the current scene becomes DOWN, the app switches to the standby scene. When all cameras shown there have recovered and the 3-second average stays at 1500 kbps or more for 10 seconds, it switches back to the scene used before standby. A camera that appears only in other scenes causes nothing when it is DOWN.

## Requirements

- **OBS Studio 30.1.0 or later** (with obs-websocket 5.4.0 or later built in). With an older OBS, automatic switching stops (a warning is shown)
- **One OBS scene collection that you choose.** The app switches scenes and hides and shows camera video only inside the scene collection chosen in the settings. Until you choose one, automatic switching is stopped (you choose it in step 2 of the first setup)
- The same PC as OBS. Releases are a zip for Windows (64-bit, amd64) and a tar.gz for Linux (amd64). There is no macOS release
  - The app can also run on another PC on the LAN ([Details](DETAILS.en.md#using-a-relay-pc-on-the-lan))

## Download and start

Get the file for your OS from GitHub Releases. Checksums are in `SHA256SUMS`.

| File | Contents |
|---|---|
| `irl-live-keeper_<version>_windows_amd64.zip` | For Windows: `irl-live-keeper.exe`, `mediamtx.exe`, documents, and licenses |
| `irl-live-keeper_<version>_linux_amd64.tar.gz` | For Linux: `irl-live-keeper`, `mediamtx`, `irl-live-keeper.service` (a service definition template), documents, and licenses |

Extracting creates one folder, `irl-live-keeper_<version>/`. MediaMTX is in the same folder as the app, and the app starts it.

### Windows

1. Extract the zip to a writable location, such as your desktop or under `C:\Tools`. Avoid locations that need extra permissions, such as under `Program Files` (`config.yaml` and logs are created in the same folder)
2. Double-click `irl-live-keeper.exe` to start it. The small window appears
   - On first run, Windows SmartScreen may show "Windows protected your PC". This exe is not code-signed. Make sure you got it from this GitHub repository and that it matches `SHA256SUMS`, then click "More info" and choose "Run anyway"

To run it in a console window (for example, to watch the logs), start `irl-live-keeper.exe --cli`. To check the version, start `irl-live-keeper.exe --version`.

### Linux

```sh
tar xzf irl-live-keeper_<version>_linux_amd64.tar.gz
cd irl-live-keeper_<version>
./irl-live-keeper
```

The console shows the sender URLs, the OBS URLs, and the admin page URL. Press Ctrl+C to stop. To keep it running, you can register it as a systemd service ([Details](DETAILS.en.md#keep-it-running-on-linux-systemd)).

### Upgrading from an alpha release

Replace the executable and start it. The settings file is read as it is, but **the OBS scene collection is "Not set", so automatic switching and hiding and showing camera video stay stopped until you choose one.** The "Cameras", "Scene switching", and "Sources" screens also cannot be opened until then. Choose the collection to use in the guide at the top of the "Status" screen ([step 2 of the first setup](#2-connect-to-obs)). If you go back to an older version after upgrading, also put back the settings file from that version ([Details](DETAILS.en.md#going-back-to-an-older-exe)).

## First setup

This section uses the following layout as an example. With one camera, skip the cam2 parts of step 4.

| OBS scene | Shows |
|---|---|
| Main | The media source of cam1 (main camera) |
| Sub | The media source of cam2 (sub camera) |
| ⚠Connection standby | A standby screen (a still image, or text such as "Please wait until the connection returns") |

### 1. Set the admin page password

On first start, `config.yaml` is created in the same folder as the app. It starts with one camera, `cam1` (Camera1), and random usernames and passwords for sending and reading.

The admin page password is not set at first. Open the admin page in a browser on the same PC, and enter a password of 8 or more characters twice.

- Windows: click "Open admin page" in the small window
- Linux: open `http://127.0.0.1:8787/` (or `admin.port` if you changed the port). You can also write a password of 8 or more characters in `admin.password` in `config.yaml` and restart

Until it is set, the page cannot be opened from the LAN or a VPN.

### 2. Connect to OBS

1. In OBS, enable the server in "Tools → WebSocket Server Settings"
2. Enter its password in "OBS WebSocket password" in the "OBS" group of the admin page's "Settings", and save (you can also write it in `obs.password` in `config.yaml`)
3. On the "Status" screen, check that OBS is connected
4. Once OBS is connected, a guide for choosing the scene collection appears at the top of the "Status" screen (until then, it asks you to start OBS). First open, in OBS, the collection you stream with. In the "OBS scene collection" field, the collection OBS is using now is already selected, so just click "Use this collection". This guide only writes the name into the settings; it does not switch OBS. If you choose a collection other than the one OBS is using now, a mismatch warning appears and the screens stay closed. In that case, click "Switch OBS back to "(the collection you chose)"" in the warning, and OBS switches and they match
5. The name you chose is stored in "Scene collection" in the "OBS" group of "Settings". To change it later, choose again there and save (when OBS is not connected, type the name; "Not set" stops automatic switching again)

Until you choose, automatic switching stays stopped, and the "Cameras", "Scene switching", and "Sources" screens are grayed out and cannot be opened. They open once you choose, and you can go on to the next steps. The app works only inside the one collection you chose. For what happens when you switch collections in OBS, see the [Details](DETAILS.en.md#the-scene-collection-and-following-renames).

### 3. Choose the standby scene

1. Create a scene in OBS for the standby screen (for example, "⚠Connection standby"). An obvious name makes it easy to notice in IRL Link that OBS entered standby
2. On the admin page's "Scene switching", choose that scene in "Standby scene" and save (you can choose only while OBS is connected)

You do not need to choose the scenes that show camera video ("Main" and "Sub" in the example). The app finds them from the media sources you create in step 5.

### 4. Set up the cameras

On the admin page's "Cameras", add cameras and name them. In the example, click "Add" to create cam2, name cam1 "Main", and name cam2 "Sub". Leave "When the connection is poor" at "Standby".

When you save on the screen, `config.yaml` looks like this.

```yaml
cameras:
  - id: cam1          # cam1 to cam8. It is part of the URL, so do not change it after creating it
    publish_pass: …   # Sender password (generated randomly by the app)
    name: Main        # Name shown on screen
    on_bad: standby   # When the connection is poor, switch to the standby scene
  - id: cam2
    publish_pass: …
    name: Sub
    on_bad: standby
obs:
  standby_scene: ⚠Connection standby
```

If you add a camera to `config.yaml` by hand, write a `publish_pass` of 8 or more characters using letters, digits, `_`, and `-` (without it, the app does not start).

If two or more cameras send over the same uplink (for example, the same phone's tethering), they share its bandwidth. Then lower the thresholds on the "Cameras" screen ("LOW rate", "OK rate") to match the number of cameras.

### 5. Create media sources in OBS

In OBS, create **one media source per camera**. In the example, put cam1's media source in the scene "Main" and cam2's in "Sub".

1. On the admin page's "Cameras", copy that camera's "OBS URL" (in the form `rtsp://…/live/cam1`)
2. Create a media source in OBS and set it up as follows
   - Turn off "Local File" and enter the URL in "Input"
   - Add `rtsp_transport=tcp` to the FFmpeg options
   - Turn on "Use hardware decoding" (without it, video may be delayed or choppy)
   - Turn off "Restart playback when source becomes active" (with it on, a black screen appears for about 2 seconds right after the app switches back on recovery)
   - Set the reconnect delay to 2 seconds

The media source name is up to you. The app identifies each camera's source by the URL path (`live/cam1`). You can read the same camera from media sources in several scenes.

### 6. Check

Automatic switching works only while OBS is streaming. To check it, start streaming in OBS to a test destination such as an unlisted stream (you can also start with "Start streaming" on the "Status" screen).

1. Send from your streaming app as described in the next section, and check on the "Status" screen that the camera becomes OK
2. Start streaming in OBS and switch to the scene "Main". Stop sending in the streaming app, and check that OBS switches to "⚠Connection standby" in about 2 seconds
3. Start sending again. Check that OBS returns to "Main" within ten-odd seconds

If something does not work, see ["Troubleshooting connections" in Details](DETAILS.en.md#troubleshooting-connections).

## Input examples for camera apps

The sender URLs are under each camera's "Destination" on the admin page's "Cameras". You can copy the whole URL and each part (address, stream key, and so on). Passwords stay hidden until you click "Show".

`<address>` is the address of this PC as seen from the streaming app. At first, it is this PC's LAN address detected at startup (you can choose it in "Destination address (this PC)" at the top of "Cameras"). `<user>` and `<password>` are random values created for each camera.

### RTMP

In apps with one URL field (OBS, It's My Live, Android RTMP Streamer, and others), enter the whole URL.

```
rtmp://<address>:1935/live/cam1?user=<user>&pass=<password>
```

In apps with separate "URL" and "Stream key" fields (Larix Broadcaster, IRL Pro, and others), split it like this.

| Field | Enter |
|---|---|
| URL | `rtmp://<address>:1935/live` |
| Stream key | `cam1?user=<user>&pass=<password>` |

- If the app has "login" and "password" fields for RTMP authentication, **leave them empty**. Put the username and password in the URL or key as `?user=…&pass=…` (MediaMTX reads only `?user=…&pass=…`)
- If the format still does not work in an app, send over SRT

### SRT

In apps with one URL field, enter the whole URL.

```
srt://<address>:8890?streamid=publish:live/cam1:<user>:<password>
```

In apps with separate "URL" and "Stream ID" (or "Key") fields, split it like this. Leave the passphrase (encryption) empty.

| Field | Enter |
|---|---|
| URL | `srt://<address>:8890` |
| Stream ID | `publish:live/cam1:<user>:<password>` |

### Sending from outside

A phone outdoors cannot reach this PC's LAN address. Replace `<address>` with an address that reaches this PC from outside (router port forwarding, a tunnel, a VPN, and so on). Forward only 1935/TCP (RTMP) and 8890/UDP (SRT) on your router. For how to do this and what to watch out for, see ["Sending from outside" in Details](DETAILS.en.md#sending-from-outside).

## More details

[Details (DETAILS.en.md)](DETAILS.en.md) covers:

- Switching rules in detail (multiple cameras, fallback scenes, manual standby, hiding only one camera, Studio Mode)
- The fixed scene collection, what stops, and following renames
- The admin page, notices (the bell), the small window, and sources
- Opening the admin page and sending from outside, and using a relay PC on the LAN
- Main `config.yaml` settings
- Troubleshooting connections
- Cautions (security, known limitations, going back to an older exe) and development

## License

[MIT License](LICENSE)

For the bundled MediaMTX v1.21.4 (MIT License, copyright aler9) and the licenses of the libraries used, see [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) and `THIRD_PARTY_LICENSES.txt` in the release (`licenses/` in this repository). irl-live-keeper is not official software by the author of MediaMTX.
