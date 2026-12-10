# SI-9 実機の確認 6a（Linux の画面なしの OBS）

日付: 2026-12-10。対象: main の `0374bb4`（SI-6・SI-8 のマージまで。`go build ./cmd/irl-live-keeper` で作った本体、版は dev）。spec: `docs/superpowers/specs/2026-12-09-scene-identity-design.md` v1.04 第9節「結合と実機」の 6a の分（task 表の SI-9）。

## 環境

- OBS Studio 33.0.2（Linux）、obs-websocket 5.7.6。専用の Xvfb `:77`（1280x720）の上で、設定は専用の `XDG_CONFIG_HOME` に閉じ込めた。websocket はポート 4466（パスワードあり）
- OBS のシーンコレクション: `TestColl`（シーン「シーン」「メイン改」「待機」）、`testcoll`（シーン「シーン」だけ）、`Untitled`。`TestColl` と `testcoll` は大文字と小文字だけが違う
- 本体: `--dir` を専用の置き場所にし、`obs.scene_collection: TestColl`、`standby_scene: 待機`、カメラ `cam1`、管理ページ 28787（loopback、パスワードあり、Basic 認証の curl）。MediaMTX は本体が起こす（RTMP 21935、SRT 28890、RTSP 28554、API 29997。1935 は使っていない）
- 道具: `tools/obsctl`（`collection`、`collections`、`watch`、`streamstatus`、`stream start|stop`）をビルドして使った。そのほかに置き場所の中に試験用の小さな道具を作った（リポジトリの外）: 本体の status を 5ms ごとに引いて変化だけを時刻つきで書く poller（`collection_state`・`connected`・`collection`、あわせて OBS の 4466 への接続の数を `/proc/net/tcp` で数える）、goobs の `CreateScene` / `SetSceneName` を送る小さな client、配信先（`rtmp_custom`）を設定する小さな client
- 時刻は同じ PC の時計（`HH:MM:SS.mmm`、JST）。curl の前後の `date`、`obsctl watch`（別の websocket のクライアントで、OBS のイベントを受けた時刻）、本体のログ、poller の4つを並べた。ばらつきは数 ms
- 配信は、**実際に配信した**（OBS の「配信」を、試験用の MediaMTX の `live/cam1` へ。録画では代えていない）

## 結果

| # | 確かめたこと | 結果 |
|---|---|---|
| 1a | 本体を `scene_collection: TestColl` でつなぐ → 一致 | 合格。`collection_state=match`、`collection=TestColl`、`collection_setting=TestColl` |
| 1b | OBS で別のコレクションに切り替える（`obsctl collection testcoll`）→ 不一致・門が閉じる・注意 | 合格。ごく短い `offline`（約 20〜60ms）を経て `mismatch`、`collection=testcoll`。注意は「OBS のシーンコレクションが『testcoll』になっています。設定のコレクションは『TestColl』です。自動の切替を止めています。」。`/api/obs/scene`・`/api/standby/on`・`/api/standby/off`・`/api/cameras/show-all` はすべて 409 `collection.locked`。9回繰り返して全部同じ |
| 1c | `POST /api/obs/collection {"name":"TestColl"}`（戻す）→ 202 → 未接続 → 一致 | 合格。9回すべて 202 `{"ok":true}`（うち1回は配信中）。status は `mismatch` → `offline`（約 15〜70ms）→ `match`。一致に戻った時点で 409 は出ない（`/api/standby/off` は `api.reason_not_streaming` の 409 で、別のもの） |
| 1d | 「OBS を戻す」の応答と OBS のイベントと補助の切断の順 | 下の「応答とイベントの順」。応答（202）は `CurrentSceneCollectionChanging` の 2〜4ms 後で、`CurrentSceneCollectionChanged` より 12〜58ms 前。補助の切断は応答とほぼ同時 |
| 1e | 一覧にない名前 | 合格。404 `api.collection_missing`（「OBS に『NoSuchColl』のコレクションがありません。」）。本体のログは `result=not_found`。末尾に空白を足した名前（`testcoll `）も 404（名前は削らない）。空の名前は 400 `api.invalid`（`reason` は `name`）。404 のあとも接続は切れず、状態は `match` のまま |
| 1f | 大文字と小文字だけが違う名前（`TestColl` と `testcoll`） | 合格。`testcoll` に切り替えると `mismatch`（比べは大文字と小文字まで完全一致） |
| 2a | 配信中の OBS 側の切替 | 合格（OBS は断らず、切り替わる）。OBS の `SetCurrentSceneCollection` は成功し、`CurrentSceneCollectionChanging` → `Changed` が来て、配信は続いた（`outputActive true`、`outputReconnecting false`。MediaMTX の RTMP 接続は 22:44:58 から 22:45:38（こちらが配信を止めたとき）まで1本のまま。切替の間に閉じていない）。本体は `mismatch`、注意も出た |
| 2b | 配信中の「OBS を戻す」 | 合格。202、`offline` を経て `match`。配信は続いた。OBS が断らないので、断りの status code と本体の応答の確かめはできていない（残りに書く） |
| 3a | websocket でコレクションの名前だけを変えられるか | できない。obs-websocket 5.7.6 の config の要求は `GetSceneCollectionList`・`CreateSceneCollection`・`SetCurrentSceneCollection` だけで、改名の要求がない（goobs の生成物にもない） |
| 3b | 代え方1: OBS を止めて、設定のフォルダの JSON とファイル名と `user.ini` を `TestColl` → `TestColl2` に変えて起こし直す | 合格。本体は OBS が止まっている間 `offline`。OBS が起きてつながった時点で、`offline` から直接 `mismatch`（`collection=TestColl2`）。注意の文は 1b と同じ形 |
| 3c | 代え方2: Xvfb の上の OBS の画面を xdotool で操作して、「シーンコレクション」→「名前を変更」で `TestColl2` → `TestColl3` | 合格（約 30ms で不一致）。ただし 30 秒の読み直しでは**ない**。OBS 33.0.2 は、改名のときにプログラムのシーンの削除と `CurrentSceneCollectionChanged`（`Changing` は来ない）を出し、本体は「OBS program scene was removed; treating as a scene collection switch」のログを出して、切断・つなぎ直しとして扱った（`offline` 約 30ms → `mismatch`）。**切断を伴わない「30秒ごとの読み直しで不一致になる」道は、この OBS では起こせなかった（残りに書く）** |
| 3d | 「設定のコレクションを変える」の代わりに、設定の保存（`obs.scene_collection: TestColl3`） | 合格。202 `apply=immediate`、すぐ `match` |
| 4a | `CreateScene` で同じ名前（「メイン改」「待機」） | 合格（断る）。`ResourceAlreadyExists (601)`: "A source already exists by that scene name." 一覧と UUID は変わらず |
| 4b | `SetSceneName` で既存の名前（「待機」→「メイン改」、新しいシーン → 「シーン」）、自分の名前への改名（「待機」→「待機」） | 合格（断る）。どれも `ResourceAlreadyExists (601)`: "A source already exists by that new scene name." 自分の名前への改名も断る。UUID は変わらず。spec 第2節の推測は正しい |
| 5a | `match`: 管理 API | 409 `collection.locked` は出ない。`PUT /api/settings`（settings ページ）は 202 |
| 5b | `mismatch`: 管理 API | `/api/obs/scene`、`standby/on`、`standby/off`、`cameras/show-all` が 409 `collection.locked`。`GET /api/obs/collections` は 200。`POST /api/obs/collection` は 202 |
| 5c | `unset`（`obs.scene_collection` を空にして保存）: status と管理 API | `collection_state=unset`、`collection_setting=""`、`collection` は OBS の今の名前（接続中は `TestColl`）。注意は「OBS のシーンコレクションを選んでください。選ぶまで、自動の切替は止まっています。」。`/api/obs/scene`・`standby/on`・`standby/off`・`cameras/show-all` が 409 `collection.locked`。`PUT /api/settings` と `POST /api/settings/preview` の `cameras` ページが 409、`PUT /api/sources/{名前}` が 409。通すもの: `GET /api/obs/collections` 200、`GET /api/sources` 200、`POST /api/settings/preview` の settings ページ 200、`GET /api/sender` 200、設定ページの保存 202。OBS が止まっている間（未接続）に空にしても `unset`（未指定は未接続より先）。このとき `POST /api/obs/collection` は 503 `api.disconnected` |
| 5d | `offline`（OBS を止めた間）: status と管理 API | `collection_state=offline`、`connected=false`、`collection=""`、`collection_setting=TestColl`。`/api/obs/scene`・`standby/on`・`standby/off`・`cameras/show-all`・`GET /api/obs/collections`・`POST /api/obs/collection` は 503 `api.disconnected`（`collection.locked` ではない）。`POST /api/settings/preview` の cameras ページは 200、`PUT /api/sources/{名前}` は 404（ロックされない） |
| 5e | 状態の移り変わり | `match` → `offline` → `mismatch`（OBS 側の切替）、`mismatch` → `offline` → `match`（戻す）、`offline` → `mismatch`（OBS を起こして別のコレクションだったとき）、`match` → `unset` → `match`（設定の保存）、`match` → `offline`（OBS を止める）。`legacy`（古い OBS）は、古い OBS がないので確かめていない |

## 応答とイベントの順（1d）

「戻す」の POST の応答、OBS のイベント（別の websocket のクライアントの `obsctl watch` と本体のログ）、本体の状態と補助の接続の数の変化を、時刻つきで並べた。接続の数は、OBS（4466）への確立済みの接続の数で、基準は本体の2本（主と補助）と `obsctl watch` の1本を足した3本。

**実行3（22:43:04、戻す、配信なし）**

| 時刻 | できごと |
|---|---|
| 22:43:04.277 | curl で `POST /api/obs/collection` を送る（直前の `date`） |
| 22:43:04.282 | OBS が `CurrentSceneCollectionChanging TestColl` を出す（`obsctl watch` が受けた時刻。本体のログ "OBS scene collection switch started" も 04.282）。同じ ms に本体のログ "scene collection switch requested … result=accepted" |
| 22:43:04.284 | curl が HTTP 202 を受け取った（直後の `date`） |
| 22:43:04.286 | status が `offline`（`connected=false`）、接続の数が 3 → 2（補助の接続が落ちた） |
| 22:43:04.296 | OBS が `CurrentSceneCollectionChanged TestColl`（本体のログ "switch finished" も 04.296） |
| 22:43:04.301 | status が `match`、接続の数が 3（つなぎ直した） |

**実行4（22:43:12）**: 送信 12.343 → `Changing` 12.349（本体のログ started と requested も 12.349）→ 202 を受け取った 12.353 → `offline` と接続 2 本が見えた 12.357 → `Changed` 12.381 → `match` と接続 3 本 12.389。

**実行5（22:43:20）**: 送信 20.428 → `Changing` 20.433（started と requested も 20.433）→ 202 を受け取った 20.436 → `offline` と接続 2 本が見えた 20.436 → `Changed` 20.467 → `match` 20.472（接続 3 本）。

そのほか 5 回（22:39:39、22:40:11、22:40:52、22:41:33、22:45:15（配信中））も同じ並びで、202 の受け取りは `Changing` の 2〜4ms 後、`Changed` の 12〜58ms 前だった。

読み取れること:

1. 本体のログの "switch requested result=accepted" は、`Changing` を受けた（started を出した）のと同じ ms に出る。応答はそのあと数 ms で返る。**応答は `Changed` を待たない**
2. 補助の接続の切断（接続 3 → 2、status の `offline`）は、`Changing` の 3〜8ms 後に見える。応答を受け取った時刻とほぼ同時で、観測の粒度（約 5ms）では前後を分けられない。本体の側のログには補助の切断を出す行がない
3. OBS 自身は、`SetCurrentSceneCollection` の応答を切替が終わってから返す（同じ `obsctl collection` の戻りは、`Changed` の 2〜3ms 後だった）。本体の 202 はそれより前に返っているので、本体は OBS の応答を待たずに、補助の接続が落ちたこと（`ErrAuxUncertain`、送ったあとの不確か）を「受け付け」として扱っている。【推測: 本体のログは受け付けの経路（OBS の応答か不確かか）を区別して出さない。時刻の並びから、不確かの経路と読んだ】
4. 状態は、切り替えの間 `offline`（未接続）で、`Changed` の 5〜8ms 後（再読み込みのあと）に `match` に戻る。OBS 側の切替のとき（22:43:01）は、`Changing` 01.249 → `offline` 01.250 → `Changed` 01.267（ログ 01.266）→ `mismatch` 01.271

## 気づいたこと

- **配信中の切替も OBS は断らない。** OBS 33.0.2（Linux）は、配信中でも `SetCurrentSceneCollection` を受け付け、配信は続く（spec 第2節の M-9 のとおり）。断りの確かめは OBS の別の版や Windows では違うかもしれない
- **改名（OBS の画面）は、`Changing` を伴わずに来る。** OBS 33.0.2 の「名前を変更」は、プログラムのシーンの削除と `CurrentSceneCollectionChanged`（`Changing` はなし）を出す。本体はこれを既存の「OBS program scene was removed; treating as a scene collection switch」で拾って、切断・つなぎ直しとして扱う。spec 第4.1節の「OBS でコレクションの名前だけを変えたときも、次の読み直しで不一致になる（切断を伴わない）」の道は、この OBS・この操作では起きなかった
- **不一致の間も、ログに「The scene "待機" is missing in OBS」（WARN、`OBS configuration warning`）が出る。** 違うコレクション（`testcoll`）には「待機」がないため。status の注意には出ていない（第4.4節のとおり。出るのはコレクションの注意だけ）が、obs の層のログには出る。さらに、ログの文は引用符が二重（`""待機""`）になっている。ユーザーには見えないログだけの話で、直すかは指揮者が決める
- 「戻す」の POST が 404 や 400 で断られたあとも、補助の接続は落ちず、状態は `match` のまま
- 配信は、試験用に OBS の配信先を `rtmp_custom`（試験用の MediaMTX の `live/cam1`）に設定して行った。OBS が空のシーンを x264 で送り、本体の status の `cam1` が `kbps` 約 6200 で `OK` になった。切替のたびに `cam1` が落ちることはなかった
- OBS の起動は、この環境では約 1 分 15 秒〜1 分半かかる（D-Bus の portal のタイムアウトのログが出る）。`obs.pid` の控えと `ss` で、ポートの PID を確かめた

## spec への申し送り

- **第9節「「OBS を戻す」」の順の記録:** 次の形で書けば足りる。「実機（OBS 33.0.2、Linux）で 9 回確かめた（うち 1 回は配信中）。`POST /api/obs/collection` は 202 を、OBS の `CurrentSceneCollectionChanging` の 2〜4ms 後に返す。補助の接続の切断（status の `offline`）はその応答とほぼ同時（5ms 以内）に見え、`CurrentSceneCollectionChanged` は応答の 12〜58ms 後。OBS 自身の応答は `Changed` のあとなので、本体の 202 は OBS の応答より前に、補助の切断の不確かを受け付けとして返したもの」
- **第4.1節の「コレクションの名前だけを変えたとき」:** OBS の画面での改名（OBS 33.0.2）は、切断を伴う道（プログラムのシーンの削除と `CurrentSceneCollectionChanged`）で来て、30 秒の読み直しは使わない。切断を伴わない道は、地図の読み直しの試験（偽の OBS）だけで確かめられている。実機（Linux の画面なし）では確かめていない。実機でこの道が起きない可能性があるなら、第4.1節に書き添えるか、ユーザーに伝える
- **第2節の推測:** 「同じ名前のシーンは作れない・改名で重ねられない」は実機（OBS 33.0.2、obs-websocket 5.7.6）で確かめた。`CreateScene`・`SetSceneName` とも `ResourceAlreadyExists (601)`。【推測】の印は外せる。自分の名前への改名も断る（`SetSceneName` で同じ名前）ことを、書き添えてよい
- **第4.5節（通す API）:** 未接続（`offline`）の間の `POST /api/obs/collection` と `GET /api/obs/collections` は、`collection.locked` にはならず 503 `api.disconnected` になる（補助の接続がないため）。仕様の「通す」の意味どおりで、食い違いではない。画面は「OBS につながっていません」を出すことになる
- **第4.4節（ログ）:** 不一致の間、obs の層のログにシーンの名前の注意（"The scene … is missing in OBS"、引用符が二重）が出る。status と画面の注意には出ない。ログまで出さないようにするか、そのままにするかは指揮者が決める

## 残り

- 古い OBS（`legacy`）: 古い OBS がないので、実機では確かめていない（偽の OBS の試験）
- 配信中の切替を OBS が断る場合の確かめ（断りの status code と、本体の 502 `api.collection_failed`）。OBS 33.0.2（Linux）は断らなかった。Windows の OBS（33.0.1 など）でも同じか、ユーザーと一緒に確かめる
- 切断を伴わない改名（30 秒の読み直しで不一致）の実機。OBS の画面の改名では起きなかった。別の OBS の版か Windows で、改名で `Changing`・`Changed` が来ないか、または来るかを確かめる
- 大文字と小文字だけが違う名前（`TestColl` と `testcoll`）は、Linux でだけ確かめた。Windows の OBS では、ファイル名が同じになるため作れない可能性がある（spec 第2節に既出）
- 画面（管理ページ）で見る「不一致の注意」と、2 つのボタン、ナビの灰色は、SI-8 の範囲。この確かめでは API と status の値だけを見た

## 後始末

- 自分で起こした本体（PID 1043975）、その MediaMTX（PID 1043986）、OBS（PID 1092229）、Xvfb `:77`（PID 1005757）、`obsctl watch`（PID 1102694）、poller（PID 1102695）を、PID を指定して止めた。止まったことは `ss`（4466、28787、21935、28554、29997、UDP 28890 のどれも待ち受けなし）と `ps`（ilk・mediamtx・obs・`Xvfb :77` なし）で確かめた
- Xvfb `:99`（PID 8241）とほかの ffmpeg には触っていない。`:99` は動いたまま
- 秘密（OBS のパスワード、本体の管理のパスワード、MediaMTX の資格情報、配信キー）は、置き場所の外に出していない・この文書に書いていない。置き場所（`/tmp/claude-1000/s/151663536218/scratchpad/si9/`）の秘密のファイル（パスワード、`config.yaml`、配信キー、curl の設定）は、終わったあとで消した
