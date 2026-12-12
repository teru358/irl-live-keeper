# リリースの本文の下書き（区切り6: シーンコレクションの指定・改名の追従・お知らせ）

- 作成日: 2026-12-11（SI-18）
- 版: v0.1
- 2026-12-12: 公開用の本文は、これを短く直した `tmp/release-notes-v0.1.0-alpha.3.md`（git の外）で進める。ここは元の下書きとして残す
- 使い方: 区切り6 の 6c を終えたあと（task 表 `2026-12-10-scene-identity-tasks.md` の「リリース」の決め）、タグと GitHub の Release を出す直前に、版の番号（下では `<版>`。例: `v0.1.0-alpha.3`）と、実機の確認の結果（SI-19）に合わせて直す。タグと Release は、出す前にユーザーに確認する
- 形は前のα版（`v0.1.0-alpha.2`。`gh release view v0.1.0-alpha.2`）に合わせた: 先頭に α版の注記（日本語と英語の2行）、`## 日本語`（変更点、修正点、更新方法、注意、同梱するもの）、`## English`（同じ並び）。今回は、**α版から上げると止まること**を、α版の注記より前の先頭に置く
- 文書の相手先: [README](../../../README.md)、[DETAILS](../../../DETAILS.md)。本文では、DETAILS の節の名前だけを書いている。出す直前に、必要ならタグの版のファイルを指す URL に直す

以下が本文の下書き。

---

**【α版から上げる方へ / If you upgrade from an earlier alpha】**
**この版は、OBS のシーンコレクションを選ぶまで、自動の切替と、カメラ映像を隠す・戻す動きが止まります。** 設定ファイルはそのまま読めますが、シーンコレクションが「未指定」になるためです。上げたあと、管理ページの「状態」の画面の上の案内で、使うコレクションを選んでください（1回だけ。OBS を起動して本体がつながると、案内に選ぶ欄が出ます）。選ぶまで、「カメラ」「シーン切替」「ソース」の画面も開けません。
**After you upgrade, automatic switching and hiding and showing camera video stay stopped until you choose an OBS scene collection.** Your settings file is read as before, but the scene collection is "Not set". Choose the collection to use in the guide at the top of the admin page's "Status" screen (once; start OBS and connect, and the guide shows a field to choose from). Until you choose, the "Cameras", "Scene switching", and "Sources" screens cannot be opened either.

**α版です。** 試験の段階のため、設定ファイルの項目、管理ページの画面、API は次の版で変わることがあります。配信の本番で使う前に、自分の環境で試してください。
*This is an alpha release. Settings, the admin page and the API may change in the next version. Try it in your own setup before using it for a real stream.*

## 日本語

### 変更点

1. **シーンコレクションの決め打ち**
   - 設定で選んだ OBS のシーンコレクション（`obs.scene_collection`）の中だけで、自動の切替と、カメラ映像を隠す・戻す動きをします。同じ名前のシーンがある別のコレクションで、思わぬ切替が起きないようにするためです
   - 未指定か、OBS の今のコレクションが設定と違う間は、自動の切替、手動の待機、隠す・戻す、「非表示にしたカメラの映像をすべて戻す」、管理ページからのシーンの選択が止まり、「カメラ」「シーン切替」「ソース」の画面も開けません（灰色になります）。「状態」の画面と小さな窓の上に注意が出ます
   - 違うコレクションになったときは、注意のボタンで、OBS を設定のコレクションに戻すか、設定のコレクションを今の OBS のものに変えられます
   - 初回の案内は2段になりました（OBS につなぐ → コレクションを選ぶ）。選ぶ場所は、案内と、「設定」の「OBS」の「シーンコレクション」です
   - コレクションを変えても、本体が隠したカメラ映像は隠したまま残ります。OBS で戻すか、元のコレクションに戻してください（DETAILS の「シーンコレクションと改名への追従」）
2. **OBS でシーンの名前を変えても、設定が追従します。** 待機シーン、シーンごとの待機先、配信開始時のシーンの名前を、本体が自動で書き直します（シーンの UUID で追います。記録は `state/scene-ids.json`）。本体が止まっている間の改名にも追従します。直せないときや、設定ファイルに書けないときは、注意で知らせます
3. **お知らせ（ベル）:** 管理ページの右上のベルで、改名に追従したことや、作り直したシーンにつなぎ直したこと、本体のエラー、コレクションとシーンの注意を知らせます。新しいお知らせには「●」が付き、開くと既読になります（`state/notices.json`）。小さな窓には、新しいお知らせの数が出ます
4. 表示の色（自動、ライト、ダーク）の切り替えを、画面の上から、「設定」の「管理ページ」にある「このブラウザの表示」へ移しました

### 修正点

（出す直前に、実機の確認 SI-19 の結果とレビューの直しに合わせて書く。今のところ、この区切りだけの修正点として書くことはない）

### 更新方法

- 実行ファイルを差し替えれば、そのまま使えます。**そのあと、上の先頭のとおり、シーンコレクションを選んでください。**
- `config.yaml` に `obs.scene_collection` が加わります。項目がなければ空（未指定）として読みます。初回に作る `config.yaml` にも、空で書かれます
- **前の版（α版）に戻すときは、実行ファイルと、そのときの設定ファイルを組で戻してください。** この版の `config.yaml` は、`obs.scene_collection` があるため、前の版は読めず、起動できません（上げる前の `config.yaml` を取っておくと確かです。DETAILS の「古い exe に戻すとき」）
- `state/` に、`scene-ids.json` と `notices.json` が増えます。前の版は読みません

### 注意
- 実行ファイルに署名をしていないため、Windows では SmartScreen の警告が出ることがあります。
- OBS Studio 30.1.0 以降（obs-websocket 5.4.0 以降）が必要です。それより古い OBS では、コレクションの確かめはせず、自動の切替が止まります。

### 同梱するもの
- MediaMTX v1.21.4（MIT License）。公式の配布物を改変せずに同梱しています。ライセンスは `THIRD_PARTY_LICENSES.txt` と `THIRD_PARTY_NOTICES.md` を見てください。

## English

### Changes

1. **A fixed scene collection**
   - Automatic switching and hiding and showing camera video work only inside the OBS scene collection chosen in the settings (`obs.scene_collection`). This keeps the app from making unexpected switches in another collection that has scenes with the same names
   - While the collection is not set, or OBS's current collection differs from the setting, automatic switching, manual standby, hiding and showing, "Show all hidden camera feeds", and choosing a scene from the admin page are stopped, and the "Cameras", "Scene switching", and "Sources" screens cannot be opened (they are grayed out). A warning appears on "Status" and at the top of the small window
   - When the collection differs, the buttons in the warning let you switch OBS back to the configured collection, or change the configured collection to OBS's current one
   - The first-time guide now has two steps (connect to OBS, then choose the collection). You choose it in the guide, or in "Scene collection" in the "OBS" group of "Settings"
   - Even if you change collections, camera video the app hid stays hidden. Show it in OBS, or switch back to the original collection (DETAILS, "The scene collection and following renames")
2. **The settings now follow scene renames in OBS.** The names of the standby scene, the fallback scenes per scene, and the scene at stream start are rewritten automatically (the app follows scenes by UUID; the record is `state/scene-ids.json`). Renames made while the app is stopped are followed too. If a rename cannot be fixed, or cannot be written to the settings file, a warning tells you
3. **Notices (the bell):** The bell at the top right of the admin page tells you about a rename that was followed, a recreated scene that was linked again, app errors, and collection and scene warnings. New notices have a "●", and opening the bell marks them read (`state/notices.json`). The small window shows the number of new notices
4. The theme color switch (auto, light, dark) moved from the top of the page to "Display in this browser", in the "Admin page" group of "Settings"

### Fixes

(Fill in right before the release, from the results of the real-machine check SI-19 and the review fixes. For now there is nothing to list as a fix of this milestone alone.)

### How to update

- Replace the executable and it works as it is. **Then choose the scene collection, as described at the top.**
- `obs.scene_collection` is added to `config.yaml`. Without it, the setting is read as empty (not set). The `config.yaml` created on first run also has it, empty
- **If you go back to the earlier alpha, put back the executable and the settings file from that time as a pair.** Because `config.yaml` of this version has `obs.scene_collection`, the earlier version cannot read it and does not start (keep your `config.yaml` from before the upgrade; DETAILS, "Going back to an older exe")
- `scene-ids.json` and `notices.json` are added under `state/`. The earlier version does not read them

### Notes
- The executable is not signed, so Windows may show a SmartScreen warning.
- OBS Studio 30.1.0 or later (obs-websocket 5.4.0 or later) is required. With an older OBS, the collection is not checked and automatic switching stays stopped.

### Included
- MediaMTX v1.21.4 (MIT License), bundled unmodified from the official release. See `THIRD_PARTY_LICENSES.txt` and `THIRD_PARTY_NOTICES.md` for licenses.
