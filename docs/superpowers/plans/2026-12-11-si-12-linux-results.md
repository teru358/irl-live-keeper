# SI-12 実機の確認 6b（Linux の画面なしの OBS）: お知らせと既読

日付: 2026-12-11。対象: main の `4ada587`（SI-10・SI-11・SI-16 のマージまで。`go build ./cmd/irl-live-keeper` で作った本体、版は dev）。spec: `docs/superpowers/specs/2026-12-09-scene-identity-design.md` v1.07 第6節（お知らせ）・第9節（task 表の SI-12: 「OBS の停止と起動、コレクションの切替でお知らせが出て、既読が保たれる」）。

## 環境

- OBS Studio 33.0.2（Linux）、obs-websocket 5.7.6。専用の Xvfb `:77`（1280x720）の上で、設定は専用の `XDG_CONFIG_HOME`（SI-9 の設定の写し）に閉じ込めた。websocket はポート 4466（パスワードあり）
- OBS のシーンコレクション: `TestColl`（シーン「シーン」「メイン改」「待機」）、`testcoll`、`Untitled`
- 本体: `--dir` を専用の置き場所にし、`obs.scene_collection: TestColl`、`standby_scene: 待機`、カメラ `cam1`、管理ページ 28787（loopback、パスワードあり）。MediaMTX は本体が起こす（RTMP 21935、SRT 28890、RTSP 28554（のち 28555）、API 29997）
- 道具: `tools/obsctl`（`collection`、`collections`）。status は curl（Basic 認証）で引き、`state/notices.json` の中身は python で番号と種類だけを取り出した
- 管理ページの画面（項7）は chromium-devtools の MCP で見た。本体は Basic 認証でも `/api/status` を通すため、ログインの画面が「ログイン済み」と見て `/` へ戻す往復になり、Basic 認証を足すだけの中継では開けなかった。そこで、置き場所の中継（python、loopback だけ）が起動時にログインして、そのクッキーを付けて転送する形にした（パスワードは画面にも記録にも出していない）。この往復は本体の問題ではなく、道具の都合
- お知らせを起こした方法: 条件は OBS のコレクションの切替（`obsctl collection` と「OBS を戻す」）。できごとは、本体が起こした MediaMTX の PID を指定して TERM で止める（`mediamtx.exit` の本体のエラー）

## 結果

番号と既読は status の `notices`（`latest` / `seen` / `unread` / `items` の id と種類）と `state/notices.json` で見た。「条件」は続いている状態、「できごと」は本体のエラー。

| # | 確かめたこと | 結果 |
|---|---|---|
| 1a | OBS を止める（TERM、`obs` の PID）→ 未接続の間の status | 合格。`connected=false`、`collection_state=offline`。お知らせは出ない（latest 0、items 空）。`notices.json` もまだない |
| 1b | OBS を起こす → つながる | 合格。`match` で `latest=0 seen=0 unread=0 items=[]`。一致の間は条件がなく、お知らせは0件のまま |
| 1c | OBS を止めて起こす間に条件の番号が保たれる（不一致の間） | 合格。不一致（id 5、`testcoll`）の間に OBS を止めると `offline`（items は空、`notices.json` は `conditions=[5]` のまま、latest 5）。起こし直すと OBS は `testcoll` で戻り、不一致に戻って **id 5 のまま**（latest 5、seen 5、unread 0）。未接続の間は分からないので並べず、番号は保った |
| 2a | `tools/obsctl collection testcoll` → 不一致の条件のお知らせ | 合格。`latest=1 unread=1 items=[(1, condition)]`。文は「OBS のシーンコレクションが『testcoll』になっています。設定のコレクションは『TestColl』です。自動の切替を止めています。」。`notices.json` の条件は `collection_mismatch`（`current=testcoll`、`setting=TestColl`） |
| 2b | 「OBS を戻す」（`POST /api/obs/collection`）→ 一致 → 条件が消える | 合格。202、すぐ `match`、`items=[]`、`unread=0`。`notices.json` の `conditions=[]`、`latest=1` は残る（番号は戻らない） |
| 2c | もう一度不一致にしたとき、同じ番号が保たれるか | **保たれない。新しい番号（1 → 2）が付く**。一致に戻った時点で、不一致の条件は「分かるときに条件がなくなった」ので消え、現れ直しは新しい番号になる。これは spec 第6.2節の「消えたあとにまた現れたら、新しい番号を付ける」のとおり。「保つ」のは、分からない間（未接続）をまたぐとき（1c と下の4・5）。値が違うもの（`testcoll` → `Untitled` → `testcoll`）は、別の条件として番号が進む（3、4）。task 表の「不一致にして戻したときに保つ」の読みは、spec への申し送りに書く |
| 3a | 既読: `upto` を latest 未満で送る | 合格。`latest=5 seen=0` に `upto=3` → `seen=3 unread=1` |
| 3b | latest より大きい `upto` | 合格。`upto=99999` → `seen=5`（頭打ち）、`unread=0` |
| 3c | seen より小さい `upto` | 合格。`upto=2` → `seen=5` のまま。200 を返す（無視） |
| 3d | 数でない `upto` | 合格。`"x"`・欠けている・`-1`・`1.5` はすべて 400 `api.invalid`（`upto`）。認証なしは 401、`X-IRL-Live-Keeper` なしは 403 |
| 3e | できごと（本体のエラー）と `last_error.notice_id` | 合格。MediaMTX を止める → `latest` が進み、できごとの id（6）が `items` に条件（5）の下に並ぶ（条件が上、できごとが下）。status の `last_error.notice_id` が同じ番号（6）。文は「MediaMTX が終了しました。」 |
| 4a | 本体（ILK）を止めて起こす（TERM → 起動）をまたぐ | 合格。止める前後の `notices.json`（latest 6、seen 5、できごと 6、条件 5）が同じ。起こし直したあとの status も `latest=6 seen=5 unread=1`、items は条件 5 とできごと 6。`last_error` はメモリの値なので起動し直しで空（`notice_id` も null）。これは spec どおり（status の `last_error` は今のまま） |
| 4b | 「再起動して反映」（`PUT /api/settings` で `mediamtx.rtsp_port` を変える。202 `apply=restart`）をまたぐ | 合格。ログは `settings saved … apply=restart` → `restart requested` → `generation stopped reason=restart` → `restart complete`。MediaMTX の PID が替わり、RTSP が新しいポートで待ち受け。前後で `latest=6 seen=6`、できごと 6、条件 5 が同じ |
| 4c | 直前に起きた新しいお知らせが、「再起動して反映」（`POST /api/restart`）で失われない | 合格。`obsctl collection Untitled`（id 7 が付く）から約0.4秒で `POST /api/restart`。保存の間隔（1秒）より前だったが、再起動のあとの status と `notices.json` に id 7（`current=Untitled`）があり、latest 7、seen 6。止めるときの書き切りが効いている |
| 5a | `obs.scene_collection` を空にした config で起こす（OBS は止めたまま）→ 未指定のお知らせ | 合格。`collection_state=unset`（未接続より先）。`latest=8` で、id 8 の条件 `collection_unset` が出る（「OBS のシーンコレクションを選んでください。選ぶまで、自動の切替は止まっています。」）。いつでも分かる条件なので、未接続でも並ぶ。同じとき、前の不一致の条件 id 7 は分からないので、`notices.json` に残り、並ばない |
| 5b | 未接続の間に対象を入れる（`PUT /api/settings`、`obs.scene_collection: TestColl`、202 `apply=immediate`）→ 未指定のお知らせが消える | 合格。status の items から id 8 が消える。`notices.json` の条件も 7 だけ（8 は消えた）。OBS はまだ止まっていて `offline` |
| 5c | そのあと OBS を起こす（OBS は `Untitled` で起動）→ 前の不一致の番号が保たれる | 合格。つながると `mismatch`、条件は **id 7 のまま**（`current=Untitled`、`setting=TestColl` が同じ値のため）。本体の起動し直し・OBS の止め起こし・設定の保存をまたいで、番号が続いた |
| 6a | 本体が動いている間に `state/notices.json` を消す | 合格。status は変わらず（メモリの値）。次の変化（`obsctl collection TestColl` で一致に戻る）の保存でファイルが戻り、`latest=8 seen=6` を含む中身が書かれた（できごと 6、条件なし）。1秒以上の間は何も書かれず、ファイルはないままだった（変化がないと書かない） |
| 6b | 消したまま、本体を止める（TERM） | 合格。止めるときの書き切りで、ファイルが戻る。続けて起こすと `latest=8 seen=6` のまま続いた（消したことで番号が戻らない） |
| 6c | 壊れたファイル（途中で切れた JSON）で起こす | 合格。ログ（WARN）「cannot read notices.json; started with an empty record and kept the old file as notices.json.broken」。`notices.json.broken` に元の中身が残り、`latest=0 seen=0 items=[]` の空から始まった。status の `obs.warnings` に「notices.json を読めなかったため（unexpected end of JSON input）、空として扱います。元のファイルは notices.json.broken に残しました。」が出る。ベル（`items`）には出ない。管理ページでは、この文が「注意」の見出しの下に1行出た。**番号が 0 から始まり直す**（latest 0。次の不一致が id 1 になった） |
| 7a | 管理ページの画面: ベルの数 | 合格。`latest=2 seen=0` の状態でページを開くと、ベルの角に「2」、名前は「お知らせ（新しいもの 2件）」（`aria-expanded` あり）。写し: `shot-bell-closed.png` |
| 7b | ベルを開く → 「●」と、閉じたあとの数 | 合格。吹き出しに、上から条件（「●」・時刻・文・「設定を開く」のリンク）、できごと（「●」・時刻・「MediaMTX が終了しました。」）。開いた時点で `seen=2`（curl で確かめた。ページが `upto` を送った）。Esc で閉じると、数が消え、フォーカスがベルに戻った。「注意」の操作の欄の「MediaMTX が終了しました。」も、ベルを開いたあとに消えた。写し: `shot-bell-open.png`、`shot-bell-after-close.png` |
| 7c | 閉じている間に新しいお知らせ（`obsctl collection Untitled` → id 3）→ 数と、開き直したときの「●」 | 合格。数字が「1」に変わるだけで、吹き出しは自動で開かない。名前は「お知らせ（新しいもの 1件）」。開くと、新しい条件（id 3）にだけ「●」が付き、既読のできごと（id 2）には付かない。写し: `shot-bell-reopen.png` |

画面の写しは `/tmp/claude-1000/s/151663536218/scratchpad/si12/` の `shot-bell-closed.png`、`shot-bell-open.png`、`shot-bell-after-close.png`、`shot-bell-reopen.png`。いずれも IP とパスワードは写っていない（ブラウザのアドレス欄は写らない範囲）ことを目で確かめた。

### 番号と既読の変わり方（要約）

`items` は id と種類（C=条件、E=できごと）。

| 手順 | latest | seen | unread | items |
|---|---|---|---|---|
| 1b OBS を起こす（一致） | 0 | 0 | 0 | なし |
| 2a 不一致（testcoll） | 1 | 0 | 1 | 1C |
| 2b 戻す（一致） | 1 | 0 | 0 | なし |
| 2c 不一致（testcoll、再び） | 2 | 0 | 1 | 2C |
| 2c 戻す → Untitled → testcoll | 4 | 0 | 1 | 4C（3C は Untitled の間だけ） |
| 2c 戻す → testcoll（再び）→ 3a〜3c | 5 | 0 → 3 → 5 → 5 | 1 → 0 | 5C |
| 1c OBS 停止（不一致のまま） | 5 | 5 | 0 | なし（5C は保存に残る） |
| 1c OBS 起動（testcoll で戻る） | 5 | 5 | 0 | 5C |
| 3e MediaMTX を止める | 6 | 5 | 1 | 5C、6E |
| 4a 本体を止めて起こす | 6 | 5 | 1 | 5C、6E |
| 4b 再起動して反映 | 6 | 6 | 0 | 5C、6E |
| 4c Untitled → 直後に再起動して反映 | 7 | 6 | 1 | 7C、6E |
| 5a 空で起こす（OBS 停止） | 8 | 6 | 1 | 8C（未指定）、6E（7C は分からず保存に残る） |
| 5b 対象を入れる（OBS 停止のまま） | 8 | 6 | 0 | 6E（7C は保存に残る） |
| 5c OBS を起こす（Untitled） | 8 | 6 | 1 | 7C、6E |
| 6a ファイルを消す → 一致に戻る | 8 | 6 | 0 | 6E |
| 6c 壊れたファイルで起動 | 0 | 0 | 0 | なし |

## 気づいたこと

- **一致の間、お知らせは0件。** OBS の停止・起動だけでは、できごとも条件も出ない（未接続は条件ではない）。「OBS の停止と起動でお知らせが出る」ではなく、「不一致の条件が、停止と起動をまたいで番号を保つ」のが実際の動き
- **MediaMTX が続けて同じ理由で止まっても、2回目はお知らせに足されない。** 本体が起こした MediaMTX を 12 秒あけて2回 TERM で止めると、ログは2回とも「MediaMTX exited unexpectedly」だが、お知らせは1件のまま（できごとの時刻も進まない）。`noteMediaMTXError` が、supervisor の `LastError` の文字列が前と同じなら見ないため（`internal/core/snapshot.go`）。spec 第6.1節の「同じ文の番号と値のエラーが続いたら、時刻と番号だけを進める」とは、時刻も番号も進まない点が違う。ただし再起動を繰り返す MediaMTX の通知としては落ち着いた動きで、直すかは指揮者が決める
- **壊れたファイルの警告の文に、英語の読み取りの理由（`unexpected end of JSON input`）が入る。** 日本語の文の中に、i18n の表を通らない英語の理由が出る。ログにも同じ理由が出る。ユーザーには、`notices.json.broken` に残したことが読める
- **壊れたファイルで起こすと、番号が 0 から始まり直す。** spec どおり（空から始める）。以前の既読を引き継げない。ベルは未読の数が増えて見える（このあと不一致が起きると id 1 から付く）
- **保存はまとめて行う。** 1秒の間隔の間にファイルを消しても、変化がなければ戻らない。本体を止めるときの書き切りで必ず戻る（6b）
- **不一致の条件は、値（今の名前と設定の名前）が同じなら同じ条件。** `testcoll` → `Untitled` → `testcoll` と切り替えると、そのつど新しい番号が付く（途中で一致に戻ったかどうかにかかわらず）。切り替えるたびに未読が1件増える動き
- 吹き出しの並びは、条件が上、できごとが下で、spec どおり。時刻は新しいできごとも古いものも「時:分」の表示
- OBS の起動は、この環境では約 1 分 15 秒〜1 分半かかる（SI-9 と同じ）

## spec への申し送り

- **task 表 SI-12 の文「不一致にして戻したときに保つ」:** 実機では、一致に戻ると不一致の条件は消え、もう一度不一致にすると**新しい番号**になる（上の 2c）。spec 第6.2節の本文は「分かるときに条件がなくなったときだけ消える。消えたあとにまた現れたら、新しい番号を付ける」で、これと合っている。保たれるのは、分からない間（未接続や、シーンの設定の注意でいう切替の途中・不一致・未指定）をまたぐ場合だけ。表の文は「OBS を止めて起こしても、不一致のままなら番号を保つ」「不一致から一致に戻すと消え、再び不一致にすると新しい番号」と直すと誤解がない。なお、シーンの設定の注意（コレクションの不一致の間に保つもの）は SI-17 の範囲で、今回は確かめていない
- **第6.1節「同じ文の番号と値のエラーが続いたら…時刻と番号だけを進める」:** MediaMTX の2回目の同じ終了は、お知らせに足されず、時刻も進まない（`noteMediaMTXError` が文字列が同じなら見ない）。spec に合わせるなら、同じ理由の終了のたびに時刻を進める（`offerError` を呼ぶ）。いまの動きのままにするなら、spec に「同じ MediaMTX のエラーが続くときは、最初の1件だけ」と書く
- **第6.2節の `notices.json` が壊れたときの警告:** status の `obs.warnings` に出る文に英語の読み取りの理由が入る。理由を i18n の表を通すか、文から外すか、決める

## 残り

- シーンの設定の注意（名前ごとに1件）の番号の保ち方: SI-17 でつなぐので、今回は確かめていない（status に scene の注意は出ていない）
- 小さな窓のお知らせの件数と、コレクションの注意の表示: この確かめでは見ていない（Linux の画面なしで、小さな窓が動かないため）
- 別ブラウザで既読にしたあとの番号の戻り（README に限界として書いた）の実機: 見ていない
- ベルの「9+」、スマホの幅、「動きを減らす」、ダークの見え方: 今回は画面を1つの幅（1100px）の既定で見ただけ。`si11` の写しと node の試験の範囲
- 古い OBS（`legacy`）の場合の未指定・不一致の「分からない」: 古い OBS がないので、実機では確かめていない
- Windows の OBS（33.0.1 など）での同じ確かめ: していない

## 後始末

- 自分で起こした本体（PID 2248786）、その MediaMTX（PID 2249871）、OBS（PID 2242092）、Xvfb `:77`（PID 2155457）、画面用の中継（python、最初の PID 2249731 と、ログインを足して作り直した PID 2543979）を、PID を指定して止めた。途中で止めた本体（PID 2162487、2237706、2240002、2247621）・OBS（PID 2155559、2163666、2231554）・MediaMTX の PID も同じ
- 止まったことは `ss`（4466、28787、28788、21935、28555、29997 のどれも待ち受けなし）と `ps`（`si12` の本体・MediaMTX・OBS・中継・`Xvfb :77` なし）で確かめた
- Xvfb `:99`（PID 8241）とほかの ffmpeg には触っていない。`:99` は動いたまま
- 秘密（OBS のパスワード、本体の管理のパスワード、MediaMTX の資格情報）は、画面にも記録にも出していない・この文書に書いていない。置き場所（`/tmp/claude-1000/s/151663536218/scratchpad/si12/`）の秘密のファイル（`config.yaml` とその控え、curl の設定、管理のパスワード、OBS の設定 `xdg`、MediaMTX の設定）は、終わったあとで消した。写しとお知らせの記録（`notices.*.json`）は残している
