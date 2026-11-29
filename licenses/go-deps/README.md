# irl-live-keeper の Go の依存のライセンス

irl-live-keeper の実行ファイルに組み込まれる Go のライブラリのライセンスです。一覧の表は `../../THIRD_PARTY_NOTICES.md` にもあります。Go の標準ライブラリのライセンスは `go-standard-library/LICENSE` です。

このフォルダは `go run ./tools/mediamtx-licenses -self` で作りました（手で直さない）。main パッケージを windows/amd64 と linux/amd64（`CGO_ENABLED=0`）で組むときに入るモジュールを `go list -deps` で調べ、各モジュールの一番上にある LICENSE・NOTICE などのファイルを `<モジュールのパス>/` に写しています。

「SPDX の見込み」は、ライセンスの本文の言い回しから機械で決めた見込みです。法的な判断ではありません。

## まとめ

- モジュールの数: 10
- Apache-2.0: 1
- BSD-2-Clause: 1
- BSD-3-Clause: 2
- MIT: 4
- MIT AND Apache-2.0: 1
- MPL-2.0: 1
- GPL・LGPL・AGPL の見込みのモジュール: なし
- ライセンスのファイルが見つからないモジュール: なし

## 一覧

| モジュール | 版 | 組み込まれる OS | SPDX の見込み | 写したファイル |
|---|---|---|---|---|
| github.com/andreykaipov/goobs | v1.11.1 | windows, linux | Apache-2.0 | `LICENSE` |
| github.com/buger/jsonparser | v1.6.1 | windows, linux | MIT | `LICENSE` |
| github.com/gorilla/websocket | v1.5.3 | windows, linux | BSD-2-Clause | `LICENSE` |
| github.com/hashicorp/logutils | v1.0.0 | windows, linux | MPL-2.0 | `LICENSE` |
| github.com/mitchellh/mapstructure | v1.5.0 | windows, linux | MIT | `LICENSE` |
| github.com/mmcloughlin/profile | v0.1.1 | windows, linux | BSD-3-Clause | `LICENSE` |
| github.com/nu7hatch/gouuid | v0.0.0-20131221200532-179d4d0c4d8d | windows, linux | MIT | `COPYING` |
| github.com/rodrigocfd/windigo | v0.2.7 | windows | MIT | `LICENSE.md` |
| golang.org/x/sys | v0.50.0 | windows | BSD-3-Clause | `LICENSE`, `PATENTS` |
| gopkg.in/yaml.v3 | v3.0.1 | windows, linux | MIT AND Apache-2.0 | `LICENSE`, `NOTICE` |
