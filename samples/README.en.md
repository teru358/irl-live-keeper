# Source samples

Sample "sources" to overlay on a stream through an OBS browser source. They have a transparent background and text with a shadow. They use no images.

| Name | Display name (Japanese) | What it shows | Values used |
|---|---|---|---|
| `line-status` | Connection status per camera | Each camera's name, bitrate and state (OK / LOW / DOWN, color-coded). A camera that is not receiving shows "no signal" | `cam1.name` `cam1.protocol` `cam1.kbps` `cam1.state` (same for cam2) |
| `standby-notice` | Standby notice | "Please wait a moment" only while standby is active; nothing otherwise | `standby.owner` |
| `clock` | Clock and stream time | The current time, and the streaming time while streaming | `now` `obs.streaming` `stream.elapsed` |
| `bad-line-banner` | Bad connection banner | A red banner "The connection is unstable" with the camera name, only while a camera is LOW or DOWN | `cam1.state` `cam2.state` `cam1.name` `cam2.name` |

The display names and the text inside the sources are in Japanese. Edit the text in the body if you want another language.

## How to use

1. Open the `sources/*.yaml` file you want. Each file is one source and starts with `- name: …`.
2. Append its contents as they are to the end of `sources.yaml` in the app's folder (the folder that holds `config.yaml`), and save. If `sources.yaml` does not exist yet, create it and write the contents starting from `- name: …` (when adding several, put them one after another).
3. The app re-reads the file every time the "Sources" page is read, so after saving, the source appears in the list. You can check the look with the preview and "Connection test".
4. In OBS, add the URL shown on the source's card on the "Sources" page as a browser source. Use the recommended width and height shown on the card (the sample's `obs_width` and `obs_height`).

## Notes

- Make sure `name` does not collide with an existing source. A name cannot be changed after the source is created.
- The samples assume camera ids `cam1` and `cam2`. If the camera ids in your settings differ (not `cam1` and so on), rewrite `cam1` and `cam2` in the body. Writing an id that does not exist shows "needs repair" on the "Sources" page. With a single camera, delete the `cam2` lines.
- You can change the look (size, color, position) by editing the `<style>` in the body. You can also edit and save it on the "Sources" page.
