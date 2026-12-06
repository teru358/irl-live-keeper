# Source samples

Sample "sources" to overlay on a stream through an OBS browser source. They have a transparent background (only "Bitrate (camera 1)" has a translucent black one) and text with a shadow. They use no images.

## How to use

1. Open "Sources" on the admin page and press "New source".
2. Enter the sample's "display name example" as the display name (any name is fine).
3. Empty the "HTML body" and paste the sample's HTML (the content of the ```html block below). You can check the look with the preview and "Simulate conditions".
4. Open "OBS URL and size" and enter the sample's "Recommended OBS size" in "Recommended width" and "Recommended height" (if you do not, it is saved with the default 800 × 200, and the preview's aspect ratio and the size of the browser source differ from the sample).
5. Press "Save". Use the URL shown in the "OBS URL and size" section as the URL of an OBS browser source. Use the sample's "Recommended OBS size" for its width and height.

## Notes

- The samples assume camera ids `cam1` and `cam2`. If the camera ids in your settings differ, rewrite `cam1` and `cam2` in the body. Writing an id that does not exist shows an error in the editor. With a single camera, delete the `cam2` lines.
- You can change the look (size, color, position) by editing the `<style>` in the body.
- For the typeface, write the names of fonts installed on the OBS PC in `font-family`. They are tried in order, and the next one is used when one is missing (the samples list Japanese fonts that come with Windows, and end with `sans-serif`). Write the name as Windows shows it under Settings → Personalization → Fonts, and put a name with spaces in `"`, as in `"Yu Gothic UI"`. The preview uses the fonts of the device you view it on, so it can look different from OBS.
- The text shown on screen (such as "受信なし") is in Japanese, in this English document too. Edit the text in the body if you want another language.

## Connection status (per camera)

- Display name example: Connection status (per camera)
- What it shows: Each camera's name, bitrate and state (OK / LOW / DOWN, color-coded). A camera that is not receiving shows "受信なし" (no signal).
- Values used: `cam1.name` `cam1.protocol` `cam1.kbps` `cam1.state` (same for cam2)
- Recommended OBS size: width 520 × height 140

```html
<style>
.line-status { font-family: "BIZ UDPGothic", "Yu Gothic UI", "Meiryo", sans-serif; font-size: 30px; font-weight: bold; line-height: 1.4; color: white; text-shadow: 2px 2px 4px black, 0 0 6px black; }
.line-status .OK { color: lime; }
.line-status .LOW { color: orange; }
.line-status .DOWN { color: red; }
</style>
<div class="line-status">
  <div>{cam1.name}　{if cam1.protocol}{cam1.kbps:0} kbps{else}受信なし{end}　<span class="{cam1.state}">{cam1.state}</span></div>
  <div>{cam2.name}　{if cam2.protocol}{cam2.kbps:0} kbps{else}受信なし{end}　<span class="{cam2.state}">{cam2.state}</span></div>
</div>
```

## Standby notice

- Display name example: Standby notice
- What it shows: Shows "しばらくお待ちください" (please wait a moment) only while standby is active; nothing otherwise.
- Values used: `standby.owner`
- Recommended OBS size: width 960 × height 160

```html
<style>
.standby-notice { font-family: "BIZ UDPGothic", "Yu Gothic UI", "Meiryo", sans-serif; font-size: 56px; font-weight: bold; text-align: center; color: white; text-shadow: 3px 3px 6px black, 0 0 10px black; }
</style>
{if standby.owner != "none"}
<div class="standby-notice">しばらくお待ちください</div>
{end}
```

## Clock and stream time

- Display name example: Clock and stream time
- What it shows: The current time, and the streaming time while streaming.
- Values used: `now` `obs.streaming` `stream.elapsed`
- Recommended OBS size: width 420 × height 120

```html
<style>
.clock { font-family: "BIZ UDPGothic", "Yu Gothic UI", "Meiryo", sans-serif; font-weight: bold; color: white; text-shadow: 2px 2px 4px black, 0 0 6px black; }
.clock .now { font-size: 48px; }
.clock .elapsed { font-size: 30px; }
</style>
<div class="clock">
  <div class="now">{now:hm}</div>
  {if obs.streaming and stream.elapsed}
  <div class="elapsed">配信時間　{stream.elapsed:hms}</div>
  {end}
</div>
```

## Bad connection banner

- Display name example: Bad connection banner
- What it shows: A red banner "回線が不安定です" (the connection is unstable) with the camera name, only while a camera is LOW or DOWN.
- Values used: `cam1.state` `cam2.state` `cam1.name` `cam2.name`
- Recommended OBS size: width 1280 × height 100

```html
<style>
.bad-line { font-family: "BIZ UDPGothic", "Yu Gothic UI", "Meiryo", sans-serif; font-size: 40px; font-weight: bold; text-align: center; padding: 10px; color: white; background: #c00000cc; text-shadow: 2px 2px 4px black; }
</style>
{if cam1.state == "LOW" or cam1.state == "DOWN" or cam2.state == "LOW" or cam2.state == "DOWN"}
<div class="bad-line">
  回線が不安定です
  {if cam1.state == "LOW" or cam1.state == "DOWN"}　{cam1.name}（{cam1.state}）{end}
  {if cam2.state == "LOW" or cam2.state == "DOWN"}　{cam2.name}（{cam2.state}）{end}
</div>
{end}
```

## Bitrate (camera 1)

- Display name example: Bitrate (camera 1)
- What it shows: Camera 1's bitrate in kbps. The color follows the state: white for OK, yellow for LOW, red for DOWN. The background is black at 0.6 opacity. Shows "受信なし" (no signal) when nothing is received.
- Values used: `cam1.state` `cam1.protocol` `cam1.kbps`
- Recommended OBS size: width 400 × height 80

```html
<style>
.bitrate { display: inline-block; padding: 6px 16px; border-radius: 8px; background: rgba(0, 0, 0, 0.6); font-family: "BIZ UDPGothic", "Yu Gothic UI", "Meiryo", sans-serif; font-size: 40px; font-weight: bold; color: white; }
.bitrate.OK { color: white; }
.bitrate.LOW { color: yellow; }
.bitrate.DOWN { color: red; }
</style>
<div class="bitrate {cam1.state}">{if cam1.protocol}{cam1.kbps:0} kbps{else}受信なし{end}</div>
```
