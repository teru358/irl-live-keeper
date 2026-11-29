# MediaMTX v1.21.4 の依存のライセンス

同梱する MediaMTX の実行ファイルに組み込まれるライブラリのライセンスです。MediaMTX 自身のライセンスは `../MediaMTX-LICENSE.txt` にあります。

このフォルダは `go run ./tools/mediamtx-licenses` で作りました（手で直さない）。MediaMTX のソースを `go mod download` で取り、main パッケージを windows/amd64 と linux/amd64（`CGO_ENABLED=0`）で組むときに入るモジュールを `go list -deps` で調べ、各モジュールの一番上にある LICENSE・NOTICE・PATENTS などのファイルを `<モジュールのパス>/` に写しています。

「SPDX の見込み」は、ライセンスの本文の言い回しから機械で決めた見込みです。法的な判断ではありません。

## まとめ

- モジュールの数: 85
- （ライセンスの本文なし）: 1
- Apache-2.0: 13
- BSD-2-Clause: 2
- BSD-3-Clause: 17
- BSD-3-Clause + MPL-2.0: 1
- ISC: 1
- MIT: 50
- GPL・LGPL・AGPL の見込みのモジュール: なし
- ライセンスのファイルが見つからないモジュール（作っていません）:
  - github.com/benburkert/openpgp@v0.0.0-20160410205803-c2471f86866c

## 一覧

| モジュール | 版 | 組み込まれる OS | SPDX の見込み | 写したファイル |
|---|---|---|---|---|
| aead.dev/minisign | v0.2.0 | windows, linux | MIT | `LICENSE` |
| code.cloudfoundry.org/bytefmt | v0.98.0 | windows, linux | Apache-2.0 | `LICENSE`, `NOTICE` |
| dario.cat/mergo | v1.0.0 | windows, linux | BSD-3-Clause | `LICENSE` |
| github.com/Masterminds/semver/v3 | v3.5.0 | windows, linux | MIT | `LICENSE.txt` |
| github.com/MicahParks/jwkset | v0.11.4 | windows, linux | Apache-2.0 | `LICENSE` |
| github.com/MicahParks/keyfunc/v3 | v3.9.1 | windows, linux | Apache-2.0 | `LICENSE` |
| github.com/Microsoft/go-winio | v0.6.2 | windows | MIT | `LICENSE` |
| github.com/ProtonMail/go-crypto | v1.1.6 | windows, linux | BSD-3-Clause | `LICENSE`, `PATENTS` |
| github.com/abema/go-mp4 | v1.7.4 | windows, linux | MIT | `LICENSE` |
| github.com/alecthomas/kong | v1.17.0 | windows, linux | MIT | `COPYING` |
| github.com/asticode/go-astikit | v0.30.0 | windows, linux | MIT | `LICENSE` |
| github.com/asticode/go-astits | v1.17.0 | windows, linux | MIT | `LICENSE` |
| github.com/benburkert/openpgp | v0.0.0-20160410205803-c2471f86866c | windows, linux | - | （なし） |
| github.com/bluenviron/gohlslib/v2 | v2.4.8 | windows, linux | MIT | `LICENSE` |
| github.com/bluenviron/gortmplib | v1.0.6 | windows, linux | MIT | `LICENSE` |
| github.com/bluenviron/gortsplib/v5 | v5.7.0 | windows, linux | MIT | `LICENSE` |
| github.com/bluenviron/mediacommon/v2 | v2.10.0 | windows, linux | MIT | `LICENSE` |
| github.com/cloudflare/circl | v1.6.3 | windows, linux | BSD-3-Clause | `LICENSE` |
| github.com/cyphar/filepath-securejoin | v0.6.1 | windows, linux | BSD-3-Clause + MPL-2.0 | `COPYING.md`, `LICENSE.BSD`, `LICENSE.MPL-2.0` |
| github.com/datarhei/gosrt | v0.13.0 | windows, linux | MIT | `LICENSE` |
| github.com/dunglas/httpsfv | v1.1.1 | windows, linux | BSD-3-Clause | `LICENSE` |
| github.com/emirpasic/gods | v1.18.1 | windows, linux | ISC | `LICENSE` |
| github.com/fsnotify/fsnotify | v1.10.1 | windows, linux | BSD-3-Clause | `LICENSE` |
| github.com/gabriel-vasile/mimetype | v1.4.13 | windows, linux | MIT | `LICENSE` |
| github.com/gin-contrib/pprof | v1.5.8 | windows, linux | MIT | `LICENSE` |
| github.com/gin-contrib/sse | v1.1.1 | windows, linux | MIT | `LICENSE` |
| github.com/gin-gonic/gin | v1.12.0 | windows, linux | MIT | `LICENSE` |
| github.com/go-git/gcfg | v1.5.1-0.20230307220236-3a3c6141e376 | windows, linux | BSD-3-Clause | `LICENSE` |
| github.com/go-git/go-billy/v5 | v5.9.2 | windows, linux | Apache-2.0 | `LICENSE` |
| github.com/go-git/go-git/v5 | v5.19.3 | windows, linux | Apache-2.0 | `LICENSE` |
| github.com/go-playground/locales | v0.14.1 | windows, linux | MIT | `LICENSE` |
| github.com/go-playground/universal-translator | v0.18.1 | windows, linux | MIT | `LICENSE` |
| github.com/go-playground/validator/v10 | v10.30.3 | windows, linux | MIT | `LICENSE` |
| github.com/goccy/go-yaml | v1.19.2 | windows, linux | MIT | `LICENSE` |
| github.com/golang-jwt/jwt/v5 | v5.3.1 | windows, linux | MIT | `LICENSE` |
| github.com/golang/groupcache | v0.0.0-20241129210726-2c02b8208cf8 | windows, linux | Apache-2.0 | `LICENSE` |
| github.com/google/gopacket | v1.1.19 | windows, linux | BSD-3-Clause | `LICENSE` |
| github.com/google/uuid | v1.6.0 | windows, linux | BSD-3-Clause | `LICENSE` |
| github.com/gookit/color | v1.6.3 | windows, linux | MIT | `LICENSE` |
| github.com/gorilla/websocket | v1.5.3 | windows, linux | BSD-2-Clause | `LICENSE` |
| github.com/jbenet/go-context | v0.0.0-20150711004518-d14ea06fba99 | windows, linux | MIT | `LICENSE` |
| github.com/kballard/go-shellquote | v0.0.0-20180428030007-95032a82bc51 | windows, linux | MIT | `LICENSE` |
| github.com/kevinburke/ssh_config | v1.2.0 | windows, linux | MIT | `LICENSE` |
| github.com/leodido/go-urn | v1.4.0 | windows, linux | MIT | `LICENSE` |
| github.com/matthewhartstonge/argon2 | v1.6.4 | windows, linux | Apache-2.0 | `LICENSE` |
| github.com/mattn/go-isatty | v0.0.23 | windows, linux | MIT | `LICENSE` |
| github.com/minio/selfupdate | v0.6.0 | windows, linux | Apache-2.0 | `LICENSE`, `NOTICE` |
| github.com/pelletier/go-toml/v2 | v2.4.3 | windows, linux | MIT | `LICENSE` |
| github.com/pion/datachannel | v1.6.3 | windows, linux | MIT | `LICENSE` |
| github.com/pion/dtls/v3 | v3.1.15 | windows, linux | MIT | `LICENSE` |
| github.com/pion/ice/v4 | v4.4.9 | windows, linux | MIT | `LICENSE` |
| github.com/pion/interceptor | v0.1.51 | windows, linux | MIT | `LICENSE` |
| github.com/pion/logging | v0.2.4 | windows, linux | MIT | `LICENSE` |
| github.com/pion/mdns/v2 | v2.2.2 | windows, linux | MIT | `LICENSE` |
| github.com/pion/randutil | v0.1.0 | windows, linux | MIT | `LICENSE` |
| github.com/pion/rtcp | v1.2.20 | windows, linux | MIT | `LICENSE` |
| github.com/pion/rtp | v1.10.6 | windows, linux | MIT | `LICENSE` |
| github.com/pion/sctp | v1.12.0 | windows, linux | MIT | `LICENSE` |
| github.com/pion/sdp/v3 | v3.0.20 | windows, linux | MIT | `LICENSE` |
| github.com/pion/srtp/v3 | v3.1.3 | windows, linux | MIT | `LICENSE` |
| github.com/pion/stun/v4 | v4.0.1 | windows, linux | MIT | `LICENSE` |
| github.com/pion/transport/v5 | v5.1.5 | windows, linux | MIT | `LICENSE` |
| github.com/pion/turn/v5 | v5.1.3 | windows, linux | MIT | `LICENSE` |
| github.com/pion/webrtc/v4 | v4.2.26 | windows, linux | MIT | `LICENSE` |
| github.com/pires/go-proxyproto | v0.16.0 | windows, linux | Apache-2.0 | `LICENSE` |
| github.com/pjbgf/sha1cd | v0.7.0 | windows, linux | Apache-2.0 | `LICENSE` |
| github.com/quic-go/qpack | v0.6.0 | windows, linux | MIT | `LICENSE.md` |
| github.com/quic-go/quic-go | v0.64.1 | windows, linux | MIT | `LICENSE` |
| github.com/quic-go/webtransport-go | v0.13.0 | windows, linux | MIT | `LICENSE` |
| github.com/sergi/go-diff | v1.3.2-0.20230802210424-5b0b94c5c0d3 | windows, linux | MIT | `LICENSE` |
| github.com/skeema/knownhosts | v1.3.1 | windows, linux | Apache-2.0 | `LICENSE`, `NOTICE` |
| github.com/ugorji/go/codec | v1.3.1 | windows, linux | MIT | `LICENSE` |
| github.com/wlynxg/anet | v0.0.5 | windows, linux | BSD-3-Clause | `LICENSE` |
| github.com/xanzy/ssh-agent | v0.3.3 | windows, linux | Apache-2.0 | `LICENSE` |
| github.com/xo/terminfo | v0.0.0-20220910002029-abceb7e1c41e | windows, linux | MIT | `LICENSE` |
| go.mongodb.org/mongo-driver/v2 | v2.8.0 | windows, linux | Apache-2.0 | `LICENSE` |
| golang.org/x/crypto | v0.58.0 | windows, linux | BSD-3-Clause | `LICENSE`, `PATENTS` |
| golang.org/x/net | v0.62.0 | windows, linux | BSD-3-Clause | `LICENSE`, `PATENTS` |
| golang.org/x/sync | v0.25.0 | windows, linux | BSD-3-Clause | `LICENSE`, `PATENTS` |
| golang.org/x/sys | v0.50.0 | windows, linux | BSD-3-Clause | `LICENSE`, `PATENTS` |
| golang.org/x/term | v0.48.0 | windows, linux | BSD-3-Clause | `LICENSE`, `PATENTS` |
| golang.org/x/text | v0.44.0 | windows, linux | BSD-3-Clause | `LICENSE`, `PATENTS` |
| golang.org/x/time | v0.15.0 | windows, linux | BSD-3-Clause | `LICENSE`, `PATENTS` |
| google.golang.org/protobuf | v1.36.11 | windows, linux | BSD-3-Clause | `LICENSE`, `PATENTS` |
| gopkg.in/warnings.v0 | v0.1.2 | windows, linux | BSD-2-Clause | `LICENSE` |
