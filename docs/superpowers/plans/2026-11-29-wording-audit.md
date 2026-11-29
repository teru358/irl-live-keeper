# 文言の総点検（2026-11-29。Fable）

- 状態: 直す所の一覧（まだ直していない。本体のコード・文の表・spec は変えていない）
- 照らしたもの: spec `docs/superpowers/specs/2026-11-20-stage2-design.md` の14章「見た目と文言の決め」の v0.37・v0.43・v0.48・v0.50・v0.52・v0.54・v0.55・v0.59
- 重さ: **直したい**（決めに反する・誤解される・画面の今の作りと合わない） / **できれば**（そろっていない・分かりにくい） / **好み**
- 例外として決めた文「回線が悪いときの切り替え先を、シーンごとに決めることができます。」（`setting_scene_fallbacks_help`）は、指摘に入れていない

**場所の略**
- 文の表: `internal/i18n/locales/ja.json`・`en.json`。鍵の前の `m:` は `messages`、`ui:` は `ui` の区分
- `app/` は `internal/web/assets/app/`。JS は1行が長いので、ファイルと関数名で示す

---

## 見た範囲と、見ていない所

**見た範囲**
- 文の表のすべての鍵: `messages` 230、`ui` 403（合わせて 633。ja と en を並べて全部読んだ）
- 文の表を通らない文: `app/*.js`（下の「grep だけ」のもの以外は通して読んだ）、`internal/web/assets/page.html`・`source.js`、`internal/web/auth.go` の `/auth/once` のページ、`internal/app/*.go`（起動の表示 `banner.go`、`app.go`）、`internal/gui/model.go`・`window_windows.go`（小さな窓）、`cmd/irl-live-keeper/*.go`、`internal/service/service_linux.go`、`internal/config/config.go` の初回の config.yaml のひな形
- 画面のどこに出るかは、コードを読んで確かめた（`main.js` の statusView、`settings.js` の field・groupView、`settings-state.js` の confirmationLines、`sources.js` の view、`shell.js` の draw、`gui/model.go` の Build）
- 機械で数えたもの: 使わない言葉、文末の「。」、数字・英字の前後の空白、半角の括弧、英語の文末の「.」、英語の言葉のゆれ、ja と en の鍵と差し込み（`{name}` など）の一致、鍵の使われ方

**見ていない所**
- `app/` のうち `html.js`・`template-lexer.js`・`editor-codemirror.js`・`reconcile.js`・`rules.js`・`icons.js` は、画面に出る文（`t(`、`aria-label`、`title`、日本語の字）を grep で探しただけ（文は見つからなかった。`editor-codemirror.js` は CodeMirror の5つの文の置き換えだけ）。`sources-state.js`・`source-body.js` は、文を出す行だけを読んだ
- `ui` の鍵の使われ方は、あやしい鍵を1つずつ grep した（`setting_`・`src_` などは、鍵を組み立てて引くので、機械では全部を確かめきれない）
- **本体を動かして画面で見ることはしていない**。スマホの幅で崩れるかどうか（3-8）と、設定の「その他」の見出しの重なり（2-27）は、コードと字数からの見込み
- Windows の小さな窓の実物（`gui/model.go` の組み立てだけを読んだ）
- README・配布物の文書、ログの文（ログは英語だけの決め）、`tools/` の開発用の道具の文
- vendor の CodeMirror が自分で出す文（本体が置き換えている5つ `editor_*` 以外）
- 本体の内部の誤り（Go の `error`）のうち、`{error}`・`{reason}` に入って画面に出るものは、入り口（4-12）だけを見た。1つずつの文は見ていない

---

## 1. 決めた言葉と違うもの

### 1-1 「送信用」が残っている（直したい）
- 鍵と今の文
  - `m:banner.publish` 「送信用 URL（配信アプリに設定する）」 / "Publish URLs (set these in your streaming app)" … 起動の表示
  - `m:banner.sensitive_note` 「送信用 URL と OBS 用 URL は管理ページで、…」 / "Find publish and OBS URLs on the admin page. …" … 起動の表示
  - `ui:window_generated` 「config.yaml を作りました。送信用 URL は管理ページで確認してください。」 / "Created config.yaml. Check publishing URLs on the admin page." … 小さな窓
  - `ui:settings_regenerate_publish` 「このカメラの送信用パスワードを作り直す」 / "Regenerate this camera’s publish password" … カメラのカードの「送信先」の中のボタン
  - `ui:confirm_regenerate_publish` 「このカメラの送信用パスワードを作り直しますか？」 / "Regenerate this camera’s publish password?" … その確認の窓の題
  - `ui:setting_publish_pass` 「送信用パスワード」 / "Publish password" … 保存の確認の窓の、変わる項目の行
  - `ui:setting_publish_user`「送信用ユーザー名」（使われていない。5-2）
  - config.yaml のひな形（`config.go` 286〜288行）「送信用 URL に出す RTMP のポート」「送信用 URL の host」
- 直す案: 「送信用 URL」→「送信先の URL」。パスワードは案が2つあるので、ユーザーに決めてほしい（決めてほしいこと A）
- 理由: v0.50 で「送り先」は「送信先」にし、「送信用」は画面の言葉として使わないと決めた。カメラのカードの欄は「送信先」「全体の URL」なのに、作り直すボタンだけ「送信用」

### 1-2 「隠す」と「非表示」が混ざっている（できれば。決めてほしいこと B）
- 鍵（14）: `m:studio.ignore`・`m:studio.hide`・`m:studio.standby`・`m:obs.legacy`・`m:switch.item_failed`・`m:switch.persist_failed`・`m:hidden.retained`・`m:hidden.write`・`m:purpose.hide_camera`、`ui:show_all`・`ui:show_all_confirm`・`ui:confirm_show`・`ui:setting_studio_mode_hide_help`・`ui:src_value_cam<n>.hidden`
- 今の文の例: 「スタジオモードのため、隠す動きを止めています。」「OBS が古いため、自動の切替と隠す・戻すを止めています。」「OBS がスタジオモードのときに、カメラを隠す動きをどうするかを決めます。」
- 直す案: 選び肢の名前と同じ「非表示」にそろえる（「非表示にする動きを止めています。」「自動の切替と、非表示・表示に戻す動きを止めています。」「…非表示にしたカメラの映像をすべて戻す」）
- 理由: v0.54 は on_bad の選び肢を「非表示」にした。同じ動きを、設定では「非表示」、注意では「隠す」と呼んでいる。ただし v0.54 の文そのものに「隠したカメラの映像をすべて戻す」があるので、決めに反するとは言えない。そろえるかどうかを決めてほしい
- 触らないもの: `ui:sender_hide`「隠す」（パスワードの目のボタン。別のこと）

### 1-3 config.yaml のひな形のコメントに、使わない言葉がある（直したい）
- 場所: `internal/config/config.go` の `defaultTemplate`（257〜318行）
- 今の文と直す案
  - 295行「書かないシーンは standby_scene へ逃がす」「fallback のシーンへ逃がす」→「standby_scene へ切り替える」「fallback のシーンへ切り替える」（「逃がす」は使わない）
  - 265行「実行ファイルと同じディレクトリの mediamtx(.exe)」→「本体と同じフォルダの mediamtx(.exe)」（「フォルダ」。画面の置き字は「本体と同じフォルダ」）
  - 268・271・283行「読み出し」→「読み取り」（画面は「OBS の読み取り」）
  - 285行「本ツールを配信 PC に置く場合」→「本体を配信 PC に置く場合」
  - 286〜288行「送信用 URL」→「送信先の URL」（1-1）
  - 298行「Studio Mode がオンの間」→「スタジオモードがオンの間」
  - 276行「表示名（日本語可）。1〜32 文字」→「名前（日本語可）。32文字まで（空にもできる）」（画面は「名前」。本体は 0 文字も受ける `config.validation_25`）
  - 268行「（spike の結果で見直す）」、317行「（…第2段階）」→ 消す（開発の覚え書き）
  - 274行「画面が空いている最小番号を付ける」→「管理ページで足すと、空いている一番小さい番号が付く」
  - 277行・298行「隠す」→ 1-2 の決めに合わせる
- 理由: 初回に利用者が開くファイルで、決めた言葉とずれている

### 1-4 「シーン別の待機先」（直したい）
- 鍵: `ui:setting_scene_fallbacks` 「シーン別の待機先」 / "Standby targets per scene" … シーン切替のページの小見出しと、行の枠の題「シーン別の待機先 1」
- 直す案: 「シーンごとの待機先」
- 理由: v0.52・v0.54 の名前は「シーンごとの待機先」。すぐ下の説明も「シーンごとに」

### 1-5 「待機 ON」「待機 OFF」「ON を押して」（直したい）
- 鍵と今の文
  - `m:switch.return` 「待機 ON の前に送った戻りの切替が届いたため、{scene} に戻りました。待機にするには、もう一度 ON を押してください。」 / "A return switch sent before standby ON arrived. Returned to {scene}. Press ON again to enter standby." … 状態の「注意」と小さな窓
  - `m:purpose.standby_on` 「手動の待機 ON」 / "standby ON"
  - `m:purpose.standby_off_monitored` 「監視シーンへの待機 OFF」 / "standby OFF to a monitored scene"
  - `m:purpose.standby_off_other` 「他のシーンへの待機 OFF」 / "standby OFF to another scene"
- 直す案
  - `switch.return`: 「「待機へ切替」の前に送った戻りの切替が届いたため、「{scene}」に戻りました。待機にするには、もう一度「待機へ切替」を押してください。」 / "A return switch sent before \"Switch to standby\" arrived, so it returned to \"{scene}\". Press \"Switch to standby\" again to enter standby."
  - `purpose.standby_on`: 「待機へ切替」 / "switch to standby"。`standby_off_*`: どちらも「復帰」 / "return"
- 理由: v0.38 でボタンは「待機へ切替」と「復帰」になり、ON・OFF のボタンはもうない。同じ種類の `switch.stale_escape` は「待機へ切替の前に…」と新しい言葉になっていて、2つがそろっていない

### 1-6 「配信停止」（直したい）
- 鍵: `m:purpose.stop_stream` 「配信停止」 / "stop stream" … 「{purpose} が失敗しました。」に入る
- 直す案: 「配信終了」 / "stop streaming"。合わせて `m:purpose.start_stream` の英語を "start streaming"（ボタンは "Start streaming"）
- 理由: v0.37 でボタンは OBS と同じ「配信開始」「配信終了」

### 1-7 管理ページのパスワードの呼び名が4つある（直したい）
- 鍵と今の文
  - `ui:setting_admin.password` 「管理ページのパスワード」 … 設定の欄
  - `ui:settings_regenerate_admin` 「管理パスワードを作り直す」、`ui:confirm_regenerate_admin` 「管理パスワードを作り直しますか？」 … すぐ下のボタンと確認の窓
  - `m:settings.admin_password_unset` 「初回の管理ページパスワードが未設定です。」
  - `m:banner.password` 「管理 API のパスワード（config.yaml を生成しました）: {password}」 … 起動の表示
- 直す案: 「管理ページのパスワード」にそろえる（「管理ページのパスワードを作り直す」「管理ページのパスワードがまだ決まっていません。先にパスワードを決めてください。」）。英語は "admin page password"（今は admin password / admin page password / Admin API password）
- 理由: 欄の名前と、その欄のボタンの名前が違う

### 1-8 「管理 API」（できれば）
- 鍵: `m:banner.admin` 「管理 API」、`m:banner.password`、`m:console.listen` 「管理 API のポート（admin.port）{port} で待ち受けできません」、`m:console.serve` 「管理 API が止まりました」
- 直す案: 「管理ページ」にする（「管理ページのポート（admin.port）{port} を使えません」）
- 理由: 画面の言葉は「管理ページ」だけ。利用者は API を知らない

### 1-9 「読み直す」が残っている（直したい）
- 鍵と今の文
  - `ui:settings_camera_no_id` 「この下書きで使える番号がありません。保存するか、設定を読み直してください。」 / "No camera numbers are available in this draft. Save or reload settings." … カメラの「追加」の下
  - `m:settings.hash_conflict` 「設定が変更されています。読み直してからやり直してください。」 / "Settings have changed. Reload them and try again." … 保存の誤り
- 直す案
  - `settings_camera_no_id`: 「使える番号がありません。保存するか、「変更を捨てる」で捨ててください。」 / "No camera numbers are available. Save, or discard your changes with \"Discard changes\"."
  - `settings.hash_conflict`: 「ほかの画面で設定が変わりました。ページを開き直してから、やり直してください。」 / "The settings were changed elsewhere. Reload the page and try again."
- 理由: v0.48 で「読み直す」のボタンは「変更を捨てる」になった。「読み直す」と言われても、押すものがない

### 1-10 「今の値」（好み）
- 鍵: `ui:settings_scene_offline_value` 「OBS につなぐと選べます（今の値: {value}）」 / "… (current value: {value})"
- 直す案: 「OBS につなぐと選べます（現在値: {value}）」
- 理由: v0.50 でソースのテストは「現在値」にした。v0.54 の文は「今の値を小さく出す」と書いているので、今のままでも決めには反しない

### 1-11 「カメラのシーン」「監視対象」「監視シーン」（できれば）
- 鍵と今の文
  - `ui:standby_need_monitored` 「今のシーンはカメラのシーンでないため、待機にできません。」（v0.43 で決めた文）
  - `m:api.reason_on_unmonitored` 「今のシーンがカメラの監視対象でないため、待機にできません」 / "The current scene is not monitored for cameras, so it cannot enter standby"
  - `m:purpose.standby_off_monitored` 「監視シーンへの待機 OFF」（1-5）
- 直す案: 画面の言葉は「カメラのシーン」にそろえる（`api.reason_on_unmonitored` を `standby_need_monitored` と同じ文に）。英語は "camera scene"
- 理由: 同じものを3つの言葉で呼んでいる。「監視対象」は spec の中の言葉

### 1-12 初回のカメラの名前と、名前のないカメラの呼び方（好み。決めてほしいこと F）
- 今: 初回の cam1 の名前は「カメラ1」 / "Camera1"（空白なし。v0.50）。名前が空のカメラは「カメラ 2（cam2）」 / "Camera 2 (cam2)"（空白あり。v0.43）
- 起きること: 初回のあとに2台目を足して名前を入れないと、「カメラ1（cam1）」「カメラ 2（cam2）」と並ぶ
- 直す案: どちらかにそろえる（「カメラ 1」 / "Camera 1" に寄せるのが、英語では自然）
- 理由: どちらも決めた形なので、決めを変えることになる

### 1-13 製品の名前の書き方（好み）
- 今: 管理ページの題と `/auth/once` のページは「IRL Live Keeper」（`ui:title`）。起動の表示（`m:banner.title`）、管理ページの下の版の字（`shell.js`）、小さな窓の確認の窓の題（`window_windows.go`）、`m:mediamtx.port` は「irl-live-keeper」
- 直す案: 人に見せる名前は「IRL Live Keeper」、コマンドとファイルの名前は `irl-live-keeper`
- 理由: 同じ画面の上と下で書き方が違う

---

## 2. 意味が分かりにくい・誤解される文

### 2-1 設定の欄の誤りに、config.yaml の鍵の名前がそのまま出る（直したい）
- 仕組み: `config.validation_*` は、起動時の config.yaml の検査と、管理ページの欄の誤りの両方に使う。画面では `settings.js` の field が `a.b` の形の鍵を欄の名前に置き換えるが、置き換えは「区分 / 欄」の形で、`.` のない鍵は置き換わらない
- 画面で出るもの
  - `m:config.validation_01`（設定 › MediaMTX の「RTMP を受け付ける」の下）「rtmp_enabled と srt_enabled の両方を false にはできません。どちらかは true にしてください。」 / "Enable rtmp_enabled or srt_enabled."
    - 案: 「RTMP と SRT の両方をオフにはできません。どちらかはオンにしてください。」 / "RTMP and SRT cannot both be off. Turn on at least one."
  - `m:config.validation_13`（シーン切替の「配信開始時に切り替えるシーン」）「on_stream_start.enabled が true のときは空にできません。」→ 画面では「配信開始時にシーンを切り替える が true のときは空にできません。」
    - 案: 「シーンを選んでください。」 / "Choose a scene."
  - `m:config.validation_14`（同じ欄）「obs.standby_scene と異なるシーンにしてください（待機シーンで配信が始まると自動で戻らないため）。」→ 画面では「OBS / 待機シーン と異なるシーンに…」（待機シーンは今はシーン切替のページにあり、OBS の区分にない）
    - 案: 「待機シーンとは別のシーンにしてください（待機シーンで配信が始まると、自動では戻らないため）。」 / "Choose a scene other than the standby scene. If the stream starts in the standby scene, it does not return automatically."
  - `m:config.validation_04`・`_05`（設定 › MediaMTX の「アプリ名」）「…（URL と SRT の streamid が壊れるため）。空にすると1段の path になります。」
    - 案: 「/ ? # : と空白は使えません（URL が壊れるため）。空にすると、URL はカメラの ID だけになります。」 / "… Leave it empty to use only the camera ID in the URL."
- 起動時だけに出るもの（`_16`・`_17`・`_27`・`_34`・`_23`・`_24`・`_12`）は、config.yaml の鍵と値のままでよい
- 理由: 画面の利用者は config.yaml の鍵（rtmp_enabled、true、path、streamid）を見ていない

### 2-2 シーンごとの待機先の誤りが、画面の作りと合わない（直したい）
- 鍵と今の文（シーン切替のページの、行の「シーン」「待機先シーン」の欄の下）
  - `m:config.validation_28` 「空にできません。元のシーン名を書いてください（空白だけの名前とは区別します）。」
  - `m:config.validation_29` 「空にできません。待機先のシーン名を書いてください（共通の待機シーンにするなら行ごと消します）。」
  - `m:config.validation_30` 「{a} 行目: {b} は obs.standby_scene（待機シーン）です。待機シーンを元にはできません。元を普通のシーンの名前に変えるか、この行を消してください。」→ 画面では「…は OBS / 待機シーン（待機シーン）です。…」
  - `m:config.validation_31` 「{a} 行目: {b} は {c} 行目と重複しています。同じシーンの待機先は1つだけです。1行にまとめてください。」
  - `m:config.validation_32` 「{a} 行目: {b}→{c} は長さ1の輪です（自分自身は待機先にできません）。fallback を別のシーン（または待機シーン）に変えてください。」
  - `m:config.validation_33` 「{a} 行目: {b} の輪になっています。輪のどこか1行の fallback を、輪の外のシーン（または待機シーン）に変えるか、その行を消して輪を切ってください。」
- 直す案（欄の名前「シーン」「待機先シーン」と、ボタン「削除する」に合わせる）
  - `_28`: 「シーンを選んでください。」
  - `_29`: 「待機先シーンを選んでください（共通の待機シーンを使うなら、この行を削除します）。」
  - `_30`: 「{a} 行目: 「{b}」は待機シーンです。待機シーンには待機先を決められません。別のシーンを選ぶか、この行を削除してください。」
  - `_31`: 「{a} 行目: 「{b}」は {c} 行目にもあります。待機先は、シーンごとに1つだけです。」
  - `_32`: 「{a} 行目: シーンと待機先シーンが同じです。待機先シーンを別のシーンにしてください。」
  - `_33`: 「{a} 行目: 待機先をたどると元のシーンに戻ります（{b}）。どれか1行の待機先シーンを、この中にないシーンに変えるか、その行を削除してください。」
  - 英語は 4-5
- 理由: 画面では選ぶ欄なので「書いてください」が合わない。「元」「fallback」「輪」「長さ1」は画面にない言葉。v0.54 で直接入力はなくなった

### 2-3 「注意」に出る待機先の知らせに、config.yaml の鍵が出る（直したい）
- 鍵: `m:fallback.scene` 「scene_fallbacks の {row} 行目: scene「{name}」が OBS にないため、この行は使われません。」、`m:fallback.target` 「scene_fallbacks の {row} 行目: fallback「{name}」が OBS にないため、共通の待機シーンを使います。」 … 状態の「注意」
- 直す案: 「シーンごとの待機先の {row} 行目: シーン「{name}」が OBS にないため、この行は使いません。」「シーンごとの待機先の {row} 行目: 待機先シーン「{name}」が OBS にないため、共通の待機シーンを使います。」 / "Fallback row {row}: the scene \"{name}\" is not in OBS, so this row is not used." "Fallback row {row}: the fallback scene \"{name}\" is not in OBS, so the standby scene is used."
- 理由: 画面の欄の名前で言わないと、どこを直すのか分からない

### 2-4 切替の誤りの文が、目的の言葉と重なる（直したい）
- 鍵: `m:switch.unconfirmed` 「{purpose} の切替（{scene}）を確認できませんでした。」、`m:switch.failed` 「{purpose} が失敗しました。」、`m:switch.partial`、`m:switch.failed_detail`、`m:switch.rejected` と、入る言葉 `m:purpose.*`（11）
- 今の見え方: 「開始シーンへの切替 の切替（シーンA）を確認できませんでした。」「手動の待機 ON が失敗しました。」「すべて表示 が失敗しました。」（「切替」が2回。日本語の言葉のあとに空白）
- 直す案
  - `purpose.*`: 「自動の待機への切替」「自動の復帰」「待機へ切替」「復帰」「配信開始時の切替」「配信開始」「配信終了」「カメラの非表示」「カメラの表示」「すべて戻す操作」
  - 文の形: 「{purpose}（{scene}）を確認できませんでした。」「{purpose}に失敗しました。」「{purpose}の一部に失敗しました: {error}」「{purpose}は、実行の直前に状況が変わったため、取りやめました。」
- 理由: 差し込む言葉と文の形が合っていない。`purpose.restore_all`「すべて表示」は、今のボタン「隠したカメラの映像をすべて戻す」と違う

### 2-5 「受け付けられません: 配信中でない」（直したい）
- 鍵: `m:api.invalid` 「受け付けられません: {reason}」 / "Cannot accept: {reason}" と `m:api.reason_*`（12） … 状態の「注意」（手動待機・配信のボタンを押したとき）
- 今の文の例: 「受け付けられません: 配信中でない」「受け付けられません: すでに待機シーン」「受け付けられません: 同じ操作が実行待ち」「受け付けられません: 未知の操作」
- 直す案: 理由を1つの文にして、前置きをなくす
  - 「配信していないため、できません。」「すでに待機シーンにいます。」「手動の待機中ではありません。」「同じ操作を実行しています。少し待ってください。」「切替の途中です。少し待ってからもう一度押してください。」（`ui:switch_busy` と同じ）「待機シーンが OBS にありません。」「本体を終了しています。」「戻り先が分からないため、待機にできません。」「この操作はできません。」
- 理由: 言い切りの断片が、です・ますの画面に出る。「受け付けられません」は何が起きたのか分からない

### 2-6 保存の確認の窓の、カメラの名前が ID だけになる（直したい。コードの直し）
- 場所: `app/settings-state.js` の confirmationLines（`cameraHeading({id:payload.camera},t)`）。「このカメラの送信用パスワードを作り直す」の確認の窓の1行目
- 今: 名前を付けたカメラでも「カメラ 1（cam1）」と出る
- 直す案: 保存してある名前を渡して「<名前>（cam1）」にする
- 理由: v0.43 のカメラの名前の形（どの画面でも「<名前>（<id>）」）

### 2-7 欠番
- `m:config.lan` を「状態の注意に出る」と見ていたが、出どころを追うと、ログに英語で出るだけだった（`internal/app/app.go` 485行）。5-3 に移した

### 2-8 `ui:settings_local`（直したい）
- 今: 「同じ PC から開いたときだけ実行ファイルとログ保存先を変えられます。」 / "Binary and log directory can only be changed from the same PC." … 設定のページの下と、2つの欄の下
- 直す案: 「「MediaMTX の場所」と「ログの保存先」は、同じ PC から開いたときだけ変えられます。」 / "\"MediaMTX location\" and \"Log folder\" can only be changed from the same PC."
- 理由: 欄の名前（「MediaMTX の場所」「ログの保存先」）と違う言葉で呼んでいる

### 2-9 `m:mediamtx.missing`（直したい）
- 今: 「MediaMTX の実行ファイルが見つかりません。{directory} に置くか、設定の mediamtx.binary で場所を指定してください。」 … 小さな窓と状態の「注意」
- 直す案: 「…{directory} に置くか、設定の「MediaMTX」の「MediaMTX の場所」で指定してください。」 / "… or set its location in Settings > MediaMTX > MediaMTX location."
- 理由: 画面の欄の名前で案内する（`m:api.disconnected` は「「設定」の「OBS」の…」と案内している）

### 2-10 小さな窓の行が、管理ページの「状態」と違う言葉になっている（できれば。決めてほしいこと E）
- 場所: `internal/gui/model.go` の Build
- 今
  - OBS の行: 「OBS ● 接続 配信停止中 <シーン>」（`ui:connected`「接続」・`ui:offline`「未接続」）。管理ページは「接続中」「未接続」（`ui:state_connected`）
  - MediaMTX の行: 「MediaMTX ● 動作中 / 起動中 / 停止」（`ui:running`・`ui:starting`・`ui:down`）。管理ページは「接続中」「未接続」（v0.43）
  - 待機の行: 「待機 なし」「待機 自動 (<シーン>)」（半角の括弧。「戻り先」の字がない）。管理ページは「自動（戻り先: <シーン>）」
- 直す案: OBS は「接続中」、待機は管理ページと同じ形（`standby_kind_*` と `standby_return_paren`）。MediaMTX は決めてほしい
- 理由: 同じ状態を2つの画面で違う言葉で言っている

### 2-11 「持ち主」（できれば）
- 鍵: `ui:settings_stream_warning` 「…待機の状態（持ち主と戻り先）が消えます。」 / "… Standby ownership and the return scene will be cleared." … 配信中に再起動する保存の確認の窓。`ui:src_value_standby.owner` 「待機の持ち主（none / auto / manual）」
- 直す案: 「…待機中（自動 / 手動）の状態と戻り先が消えます。」 / "… The standby state (auto / manual) and the return scene will be cleared."。値の一覧は「待機の種類（none / auto / manual）」 / "Standby kind (none / auto / manual)"
- 理由: 「持ち主」は spec の中の言葉で、画面のほかの所には出ない（v0.19 の文は「持ち主と戻り先」と書いているので、決めを変えることになる）

### 2-12 「シーンの地図」（できれば）
- 鍵: `m:obs.map` 「シーンの地図を読めないため、カメラの対応と項目を空にしています（理由: {reason}）。」 / "Cannot read the scene map. Camera links and items are empty (reason: {reason})."
- 直す案: 「OBS のシーンとソースの並びを読めないため、カメラのシーンが分かりません（理由: {reason}）。」 / "Cannot read the scenes and sources from OBS, so camera scenes are unknown (reason: {reason})."
- 理由: 「地図」「項目」は内部の言葉

### 2-13 何を指すのか・何をすればよいのかが分からない注意（できれば）
- `m:obs.media` 「{name} が映っていない可能性があります。」（{name} は OBS のメディアソースの名前）→ 「OBS のメディアソース「{name}」が映像を受け取れていない可能性があります。」
- `m:obs.source_missing` 「{name}のメディアソースが OBS に見つかりません。」→ 「{name}のメディアソースが OBS に見つかりません。カメラのページの OBS 用 URL で、メディアソースを作ってください。」
- `m:switch.restore_failed` 「表示に戻せなかった項目があります。もう一度押してください。」→ 「表示に戻せなかったものがあります。もう一度「隠したカメラの映像をすべて戻す」を押してください。」
- `ui:confirm_show` 「手で隠した分も、元の表示に戻ります。」 / "Feeds you hid by hand come back too." → 「OBS で自分で非表示にしたカメラの映像も、表示に戻ります。」 / "Camera sources that you hid yourself in OBS are shown too."
- `m:obs.standby_unset` 「…シーン切替で選んでください。」→ 「…「シーン切替」のページで選んでください。」
- `ui:settings_pending_urls` 「OBS のメディアソースの URL はまだ書き換えていません。「カメラ」の「送信先」で確認してください。」→ 「…「カメラ」の「送信先」の OBS 用 URL を、OBS のメディアソースに入れ直してください。」
- 理由: 名前だけ・「押してください」だけでは、どれのことか分からない（v0.59 の `obs.stale_credentials` と同じ考え）

### 2-14 MediaMTX の書き方と「api」（できれば）
- 鍵: `m:mediamtx.exit` 「mediamtx が終了しました。」、`m:mediamtx.exit_error`、`m:mediamtx.start` 「mediamtx を起動できません」、`m:mediamtx.port` 「mediamtx.{name} のポート {port}（{network}）を使えません。」、`m:mediamtx.credentials` 「api の資格情報を作れません」
- 直す案: 「MediaMTX が終了しました。」「MediaMTX を起動できません」「MediaMTX の {name} のポート {port}…」「MediaMTX の API の資格情報を作れません」
- 理由: 画面のほかの所は「MediaMTX」。小文字はファイルの名前（mediamtx.yml）だけにする

### 2-15 配信アプリの欄の言葉（できれば）
- `ui:sender_streamid` 「streamid」 / "Stream ID" → 「ストリーム ID」（日本語だけ英字の内部の名前）
- `ui:sender_key` 「キー」 / "Key" → 「ストリームキー」 / "Stream key"（config.yaml のひな形は「ストリームキー」。配信アプリの欄もこの名前）
- `ui:sender_rtmp_hint` 「…配信アプリの login・password の欄は空のままにしてください。」→ 「…配信アプリのユーザー名とパスワードの欄は空のままにしてください。」
- `ui:setting_app_help` 「RTMP の送信 URL に含める名前です。」→ 「送信先の URL に入る名前です（例: …/live/cam1）。」
- 理由: 専門の語と、「送信 URL」（ほかは「送信先」「全体の URL」）

### 2-16 ソースのテストの言葉がそろっていない（できれば）
- 今
  - `ui:src_obs` 「OBS にも反映」 / "Apply to OBS"（スイッチ）、`ui:src_obs_need_test` 「テストの状況を選ぶと、OBS にも映せます。」、`ui:src_obs_streaming` 「配信中は、テストを OBS に映せません。」、`m:sources.test_streaming` 「配信中はテストを OBS に反映できません。」
  - 配信が始まったとき: `ui:src_stopped` 「配信が始まったため、OBS へのテスト反映を解除しました。」
- 直す案: 「反映」にそろえる（「テストの状況を選ぶと、OBS にも反映できます。」「配信中は、テストを OBS に反映できません。」）
- 理由: 「映す」「反映」が混ざる
- `m:sources.test_stream_started`・`m:sources.test_timeout` は使われていない（5-2）

### 2-17 ソースの本文の誤りの言葉（できれば）
- `m:template.html_branch` 「…枝の中で要素を閉じてください。」→ 「…{if} の中で開いた要素は、その中で閉じてください。」
- `m:template.unknown` 「…知らない値の名前です。」→ 「…値の一覧にない名前です。」
- `m:template.format` 「…型に合わない形です。」→ 「…この値には使えない書式です。」
- `m:template.css_escape` 「…CSS の逆斜線は使えません。」→ 「…CSS の \（バックスラッシュ）は使えません。」
- `m:template.syntax` 「…テンプレートの書き方が正しくありません。」→ 「…{ } の書き方が正しくありません。」（画面の「ひな形」`ui:src_template` と別のものなのに、同じ「テンプレート」に聞こえる）
- 理由: 「枝」「型」は内部の言葉

### 2-18 ほかの保存と重なったときの知らせに、鍵がそのまま出る（できれば。コードの直し）
- 場所: `app/settings-flow.js` の applyLoaded（`t('settings_conflicts')+' '+rebased.conflicts.join(', ')`）
- 今: 「ほかの保存で変わった項目の下書きを取り消しました。 switch.fail_kbps, cameras[cam1].name」
- 直す案: 鍵を欄の名前に置き換える（「…取り消しました: LOW にするしきい値、カメラ1（cam1）の名前」）
- 理由: config.yaml の鍵が画面に出る

### 2-19 起動時の config.yaml の誤りの中身が、日本語でも英語で出る（直したい。コードの直し）
- 場所: `internal/app/app.go` 428行（`i18n.Render(i18n.EN, field.Message)`）
- 今: 日本語の本体でも「設定が不正です:\n  - obs.port: Use 1 to 65535 (current 0).」と出る（小さな窓と起動の表示）
- 直す案: 本体の言語で組み立てる。`m:console.config_invalid` は「config.yaml に誤りがあります:」に（「不正」は強い言葉）
- 理由: 日本語の `config.validation_*` が、起動時には使われていない
- 2-1・2-2 との兼ね合い: 2-1・2-2 は同じ鍵を画面の言葉（「選んでください」「オフにはできません」）に寄せる。起動時（config.yaml を手で書いた人に出る）にも同じ文が出ることになるので、どちらかにする。(a) 鍵を分ける（画面用と config.yaml 用。確かだが鍵が増える） (b) どちらでも通る言い方にする（「シーンを指定してください」「RTMP と SRT のどちらかは有効にしてください」）。起動時は行の頭に鍵の名前（`on_stream_start.scene:` など）が付くので、(b) でも場所は分かる。おすすめは (b)

### 2-20 `m:console.config_load` の日本語と英語が違う（できれば）
- 今: 「設定ファイルを読み込めません。」 / "Cannot read or parse config.yaml."
- 直す案: 「config.yaml を読み込めないか、書き方が正しくありません。」
- 理由: 英語だけが書き方の誤りも言う。ファイルの名前は、ほかの文では「config.yaml」

### 2-21 「配信 PC」「この PC」「同じ PC」（できれば）
- 鍵: `ui:api.setup_local` 「配信 PC で、管理ページのパスワードを先に決めてください。」 / "Set the admin password on the streaming PC first."
- 直す案: 「本体を動かしている PC で、管理ページのパスワードを先に決めてください。」 / "Set the admin page password on the PC that runs the app first."
- 理由: 本体を中継 PC に置く使い方があり（config.yaml のひな形）、「配信 PC」とは限らない。ほかの文は「同じ PC」「この PC」

### 2-22 「LAN から開く」の場所の案内（できれば）
- 鍵: `ui:phone_disabled` 「設定で「LAN から開く」をオンにしてください。」、`m:phone.lan_disabled` 「「LAN から開く」をオンにしてください。」、`ui:src_lan_hint` 「…設定の「LAN から開く」をオンにしてください。」。英語は "Enable LAN access (first / in settings)."
- 直す案: 「設定の「管理ページ」の「LAN から開く」をオンにしてください。」 / "Turn on \"Allow LAN access\" in Settings > Admin page."
- 理由: 設定は4つの区分に分かれている。英語は欄の名前（"Allow LAN access"）と違う

### 2-23 シーンごとの待機先の欄の説明（できれば）
- 鍵: `ui:setting_scene_help` 「切替の対象になる OBS のシーンです。」 / "OBS scene to use for switching."
- 直す案: 「回線が悪くなったときに、待機先へ切り替える元のシーンです。」 / "The scene to switch away from when its connection is poor."
- 理由: 「切替の対象」が、切り替える前なのか先なのか分からない（v0.59 は配信開始時のシーンの欄からこの説明を外した。今は待機先の行だけに出る）

### 2-24 スタジオモードのときの動きの説明（できれば）
- 鍵: `ui:setting_studio_mode_hide_help` 「OBS がスタジオモードのときに、カメラを隠す動きをどうするかを決めます。」。選び肢は「待機」「何もしない」「非表示」
- 直す案: 「OBS がスタジオモードのとき、「回線が悪いときの動き」が「非表示」のカメラをどうするかを決めます。」
- 理由: どのカメラに効くのかが分からない。カメラの欄の名前で言う

### 2-25 小さな窓のボタンと確認（できれば）
- `ui:window_exit` 「終了」 / "Exit"、`ui:window_restore` 「元に戻して再起動」 / "Restore and restart" → 「終了する」「元に戻して再起動する」（v0.37: ボタンは動詞。ほかの3つは「管理ページを開く」「ログを開く」「もう一度試す」）
- `ui:window_exit_confirm` 「終了しますか？」 / "Exit the app?" → 「本体を終了しますか？」（英語は「本体を」と言っている。「本体を再起動しますか？」と同じ形）

### 2-26 「小さな窓」と「窓」（できれば）
- 鍵: `ui:setting_gui` 「窓」 / "Window"（設定 › その他の見出し）、`ui:setting_close_action` 「窓を閉じるときの動き」 / "Close action"、`ui:setting_language_help` 「小さな窓、起動時の表示、管理ページの言語です。」 / "… the small window …"、`ui:restart_help` 「…小さな窓かログを見てください。」 / "… Check the app window or logs."
- 直す案: 見出しは「小さな窓（Windows）」 / "App window (Windows)"。英語は "app window" にそろえる。`setting_close_action` の英語は "When the window is closed"
- 理由: 同じものを「窓」「小さな窓」、英語で "Window" "small window" "app window" と呼んでいる。この設定は Windows でだけ効く

### 2-27 設定の「その他」で、見出しと欄の名前が同じになる（好み。コードから読んだ見込み）
- 場所: `app/settings.js` の groupView（区分の中の config の節ごとに見出しを出す）
- 今: 「言語」の見出しのすぐ下に、欄の名前「言語」
- 直す案: 節が1つの欄だけのときは見出しを出さない
- 理由: 同じ字が2回並ぶ

### 2-28 長い注意 `m:obs.slow_reader`（できれば）
- 今（5文）: 「{name}の映像を OBS が読み切れていません（MediaMTX が映像を捨てています）。つなぎ直した直後なら、しばらくで消えることがあります。続くときは、送るビットレートや解像度を下げてください。OBS のメディアソースの「ハードウェアデコードを使用」が切れていれば、入れてください。」
- 直す案: 「{name}の映像を OBS が読み切れていません。続くときは、配信アプリのビットレートか解像度を下げるか、OBS のメディアソースの「ハードウェアデコードを使用」をオンにしてください。」
- 理由: 状態の「注意」とカメラのページに出て、スマホでは画面の大半を取る

### 2-29 そのほかの小さな言い回し（好み）
- `ui:settings_saved` 「保存を受け付けました。」、`ui:settings_restart_accepted` 「再起動を受け付けました。」→ 「保存しています。」「再起動しています。」（英語は "Saving…"。4-6）
- `ui:publish_reset_warning` 「MediaMTX が起動し直すので、…」→ 「MediaMTX が再起動するので、…」（ほかは「再起動」）
- `ui:settings_camera_comments` 「…config.yaml の cameras 区分の中のコメントは残りません。」→ 「…config.yaml の cameras: の中のコメントは消えます。」
- `ui:setting_name_help` 「管理ページに表示するカメラの名前です。」→ 「画面に出すカメラの名前です。」（小さな窓とソースの `{cam1.name}` にも出る）
- `ui:setting_low_sec_help` 「…下回ってから、LOW にするまでの秒数です。」→ 「…LOW と判断するまでの秒数です。」（欄の名前は「LOW と判断するまでの秒数」）
- `m:api.internal`「ログを見てください。」、`ui:failed`「ログを見てください。」、`ui:settings_failed`「ログを確認してください。」→ どちらかにそろえる
- `sources.js` の一覧の「おすすめの幅: 1920 × おすすめの高さ: 1080」→ 「おすすめの大きさ: 1920 × 1080」
- `m:banner.host_missing`・`m:banner.outdoor` 「host を 127.0.0.1 にしています」「host をポート転送やトンネルのアドレスに置き換える」→ 「アドレスを…」（「host」は URL の中の英字の呼び名）

---

## 3. 文の形

### 3-1 文末の「。」がそろっていない（できれば。決めてほしいこと C）
- 数えた結果: です・ます・ください・ません で終わるのに「。」がない鍵が 41
- 案の決まり: **述語で終わる文には「。」を付ける。見出し・ボタン・選び肢・札・欄の中の置き字には付けない**
- この決まりで直す鍵
  - 起動の表示とコマンド: `m:service.*`（14: root・root_user・write_error・missing・install_user・install_system・uninstall_user・uninstall_system・linger・lan・vpn・usage・linux_only・need_value）、`m:banner.lan_note`、`m:console.pause`、`m:console.rollback`
  - 画面: `ui:settings_remove_pending` 「保存すると削除します」、`ui:settings_scene_offline` 「OBS につなぐと選べます」、`ui:settings_scene_missing` 「OBS にありません」、`ui:src_values_empty` 「一致する値がありません」、`ui:settings_unsaved_bar` 「保存していない変更があります」（隣の `ui:settings_not_saved` は「保存していません。」）
  - 素材の理由（一覧の行の中）: `m:source_files.reason_*`（13）。`reason_name_collision`・`reason_bad_name` は2文なのに終わりだけ「。」がない
  - `m:api.reason_*` は 2-5 で文にする
- そのままでよいもの: `ui:settings_restart_note` 「＊ 保存すると本体が再起動します」（v0.37 で決めた形）、`ui:settings_scene_choose`（選ぶ欄の置き字）、`ui:editor_no_diagnostics`（エディターの中の札）

### 3-2 ボタンの中の「。」（好み）
- 鍵: `ui:sender_copied` 「コピーしました。」 … 「コピーする」のボタンの字が、押したあと 2.5 秒この字に変わる（`main.js` の senderField）
- 直す案: 「コピーしました」（ボタンの字には「。」を付けない）

### 3-3 敬体でない文（できれば）
- `m:banner.outdoor` 「屋外から送るときは、host をポート転送やトンネルのアドレスに置き換える（stream.publish_host で固定できる）」。すぐ上の `m:banner.host_missing` は「…固定できます」
- `m:banner.publish` 「送信用 URL（配信アプリに設定する）」
- `m:hidden.version` 「知らない版 {version}」、`m:hidden.entry` 「entries[{index}] が不正（state={state}）」（`m:hidden.load` の {error} に入る）
- 直す案: 「…アドレスに置き換えてください（stream.publish_host で固定できます）。」「送信先の URL（配信アプリに設定します）」「版 {version} は読めません」「{index} 番目の記録が正しくありません」

### 3-4 数字と助数詞の間の空白（できれば。決めてほしいこと D）
- 今: 「8 文字以上にしてください（現在 {a} 文字）。」（`m:config.validation_08`）と「8文字以上にしてください。」（`ui:setup_short`・`ui:setting_admin.password_help`・`ui:console.password_unset`）。同じパスワードの決まりが、欄の誤りと説明で違う書き方
- 案の決まり: **数字と日本語の助数詞の間は空けない（8文字、3回、60秒、1行、32文字）。数字と英字の単位の間は空ける（5 MiB、620 kbps）。数字だけの範囲のあとは空ける（1〜65535 の範囲）**
- この決まりで直す鍵: `m:config.validation_08`・`_25`（「0〜{a} 文字」「現在 {b} 文字」）・`_21`（「{a}〜{b} 台」「現在 {c} 台」）・`_30`〜`_33`（「{a} 行目」）、`m:fallback.scene`・`fallback.target`（「{row} 行目」）、`m:hidden.retained`（「{count} 件」）、`m:template.*`（21: 「{line} 行 {column} 文字目」）、config.yaml のひな形 276行「1〜32 文字」・295行「3 段以上」「1 回だけ」
- 差し込み（`{a}`）の前後は空けるという決まりにする手もある（今の多数派）。そのときは `ui:setup_short` などの3つを「8 文字」にする

### 3-5 英字のあとの空白がない（できれば）
- `m:source_files.limit` 「…1ファイル5 MiB、合計100 MiBです。」→ 「…合計100 MiB です。」
- `m:source_files.reason_too_large` 「1ファイルの上限5 MiBを超えています」→ 「…5 MiB を超えています。」
- `m:source_files.name_too_long` 「…（日本語41字＋.pngが目安です）。」→ 「…（日本語41字＋ .png が目安です）。」
- 理由: ほかの文は、英字と日本語の間を空けている（「OBS に」「URL を」）

### 3-6 日本語の中の半角の括弧（できれば）
- 鍵: `ui:setting_fail_kbps` 「LOW にするしきい値 (kbps)」、`ui:setting_recover_kbps` 「回復のしきい値 (kbps)」、`ui:setting_recover_sec` 「回復の継続 (秒)」。小さな窓の行（`gui/model.go`）の「 (SRT)」「 (<シーン>)」
- 直す案: 全角の括弧（「LOW にするしきい値（kbps）」）。ほかの文は全部全角（「受信のビットレート（kbps）」）
- 合わせて: `ui:setting_recover_sec` 「回復の継続 (秒)」は、並ぶ欄「LOW と判断するまでの秒数」「DOWN と判断するまでの秒数」と形が違う → 「回復と判断するまでの秒数」（v0.43 の並びの文は「回復の継続」と書いているので、決めを変えることになる）

### 3-7 名前の差し込みの形がそろっていない（できれば）
- 今
  - 「」で囲む: `ui:stream_start_scene` 「OBS は「{scene}」のシーンに…」、`m:obs.stale_credentials` 「メディアソース「{name}」」、`m:sources.reserved_name`、`ui:src_confirmdelete`
  - 空白で区切る: `m:obs.scene_missing` 「シーン {name} が OBS にありません。」、`m:obs.legacy_url` 「メディアソース {name} の URL が…」、`m:obs.media` 「{name} が映って…」、`m:switch.return`・`switch.stale_escape`・`switch.off_*`（6）「{scene} に戻りました」「{scene} の回線が良くないため、{to} に移りました。」、`ui:manual_off_hint` 「{scene} に戻ります。」、`ui:fallback_of` 「{scenes} の待機先」
  - 括弧に入れる: `m:switch.start_missing` 「配信開始時の切替先（{scene}）」、`m:switch.unconfirmed`
- 案の決まり: **利用者が付けた名前（シーン・メディアソース・ソース）は「」で囲み、前後を空けない。カメラの名前（「<名前>（<id>）」）はそのまま続ける。札の形（「戻り先: {scene}」）は囲まない**
- 理由: シーンの名前に空白や助詞に見える字があると、どこまでが名前か分からない（例: 「配信 に戻りました」）

### 3-8 長くて、スマホの幅で場所を取りそうな文（できれば。画面では見ていない）
- `m:obs.slow_reader`（約170字。2-28）
- `ui:settings_lan_notice`（約150字）: 「LAN から開く」のスイッチの下にいつも出て、オンにするときの確認の窓にも同じ文が出る → スイッチの下は短い文（「通信は暗号化されません。ルーターでこのポートを転送しないでください。」）にし、全部は確認の窓だけにする
- `ui:sender_address_help`（約110字。3文）: カメラのページの一番上 → 3文目（「config.yaml の stream.publish_host に書いたアドレスは、先頭に並びます。」）は README に移す
- `ui:setting_language_help`（2文）、`ui:settings_stream_warning`（2文）は今のままでよい

### 3-9 OBS のメニューの書き方（好み）
- 今: `ui:obs_guide` 「OBS の［ツール］→［WebSocket サーバー設定］」、`ui:src_steps` 「OBS の「ソース」で「＋」→「ブラウザ」」、`m:studio.hide` 「OBS の『シーンを複製』」、`m:obs.slow_reader` 「「ハードウェアデコードを使用」」
- 直す案: 「」にそろえる（［ ］と『 』をやめる）

### 3-10 範囲の記号（好み）
- 鍵: `ui:src_value_stream.congestion` 「送信の混雑度（0–1）」。ほかは「〜」（「1〜65535」「cam1〜cam8」）
- 直す案: 「（0〜1）」

### 3-11 見て、そろっていたもの（直す所なし）
- 確認の窓の題はすべて「〜しますか？」（`confirm_*`・`stream_*_title`・`show_all_confirm`・`settings_discard`・`src_discard`・`src_confirmdelete`・`window_exit_confirm`）。ボタンは「はい」「いいえ」
- 欄の説明（`setting_*_help`）はすべて です・ます で「。」あり。欄の誤り（`config.validation_*`）は「〜してください。」「〜できません。」
- 知らせ（`settings_applied`・`settings_discarded`・`src_saved` など）は「〜しました。」
- 「アプリ」（本体の意味）、「確かめ」、「破棄」、「住所」、「回復先」、「送り先」、「フォルダー」は、文の表に1つもない

---

## 4. 英語

### 4-1 待機先の英語が3つある（直したい。決めてほしいこと G）
- 今: `ui:fallback_of` "Standby target for {scenes}"、`ui:setting_scene_fallbacks` "Standby targets per scene"、`ui:setting_fallback` "Fallback scene"、`m:config.validation_29`・`_32`・`_33`・`m:fallback.target` "fallback (scene)"
- 直す案: "Fallback scene" にそろえる（"Fallback for {scenes}"、"Fallback scenes"）。日本語の「待機シーン」= "Standby scene"、「待機先シーン」= "Fallback scene"
- 理由: 同じものを2つの英語で呼んでいる。"Standby" は v0.48 で、並ばないように言い分けると決めた言葉

### 4-2 回線が悪い、の英語が4つある（直したい）
- 今: `ui:setting_on_bad` "When the connection is bad"、`ui:setting_on_bad_help` "gets bad"、`ui:setting_scene_fallbacks_help` "is poor"、`ui:setting_standby_scene_help` "when a connection fails"、`ui:setting_fallback_help` "has a failed connection"、`m:switch.off_*` "is poor"
- 直す案: "poor" にそろえる（"When the connection is poor"、"Shared standby scene used when the connection is poor."、"Scene to switch to when the selected scene's connection is poor."）
- 理由: 日本語はどれも「回線が悪い」。"failed" は切れたことだけに聞こえる

### 4-3 Publish と Destination（直したい。1-1 と合わせて決める）
- 今: 「送信先」は "Destination"（`sender_link`・`camera_destination`・`sender_address`）。同じカードの中のボタンは "Regenerate this camera’s publish password"。ほかに "Publish URLs"（`banner.publish`）、"publishing URLs"（`window_generated`・`setting_app_help`）、"publish and OBS URLs"（`banner.sensitive_note`）
- 直す案: URL は "destination URL(s)"。パスワードは日本語の決め（決めてほしいこと A）に合わせて "destination password" か "streaming app password"

### 4-4 Auto と Automatic（できれば）
- 今: `ui:auto` "Automatic"（小さな窓の待機の行）と `ui:standby_kind_auto` "Auto"（管理ページの同じ行）。`ui:settings_default_obs_read_host` "Automatic (127.0.0.1)" と `ui:setting_option_auto` "Auto"。`ui:setting_auto_enabled` "Automatic switching" と `m:obs.legacy` "Auto switching"
- 直す案: 値は "Auto"、機能の名前は "Automatic switching"

### 4-5 意味が日本語と合っていない・誤解される英語（直したい）
- `m:config.validation_28`・`_30`・`_31` "source scene" / "It cannot be a source." / "one row per source scene" → "scene"（2-2 の案: "Choose a scene."、"Row {a}: \"{b}\" is the standby scene and cannot have a fallback. Choose another scene or delete this row."、"Row {a}: \"{b}\" is also in row {c}. Each scene can have only one fallback."）。"source" は OBS のソースとブラウザソースの言葉
- `m:config.validation_12` "Use 0 for the receiving port, or 1 to 65535" → "Use 0 (same as the receiving port) or 1 to 65535"
- `m:config.validation_14` "Auto return cannot leave the standby scene at stream start." → 2-1 の案
- `ui:setting_low_sec_help` "Seconds below the failure threshold before classifying as LOW." → "Seconds below the threshold for LOW before it is judged LOW."（欄の名前は "Threshold for LOW"。"failure threshold" という欄はない）
- `ui:src_test` "Connection test"（「回線の状況のテスト」）→ "Simulate conditions"。回線をテストする機能に聞こえる
- `ui:src_obs` "Apply to OBS"（「OBS にも反映」）→ "Also show in OBS"
- `ui:settings_regenerate_restart_mode` "Creating it again restarts the app."、`ui:settings_regenerate_immediate` "Creating it again applies at once." → "Regenerating it restarts the app." "Regenerating it applies immediately."（ボタンは "Regenerate"。`settings_immediate` は "immediately"）
- `ui:stream_stop_note` "Viewers will lose the picture." → "The stream will end for viewers."

### 4-6 日本語と形が違う英語（できれば）
- `ui:settings_saved` 「保存を受け付けました。」 / "Saving…"（2-29 と合わせて、どちらかに寄せる）
- `ui:connected` 「接続」 / "Connected"、`ui:offline` 「未接続」 / "Disconnected" と、`ui:state_not_connected` 「未接続」 / "Not connected" → "Not connected" にそろえる
- `ui:sender_user` 「ユーザー名」 / "User" → "Username"。`ui:setting_read_user` 「読み取りユーザー名」 / "Read user" → "Read username"（説明は "Username for …"）
- `m:api.unauthorized` "Please sign in." → "Please log in."（ボタンは "Log in" "Log out"）
- `m:sources.test_timeout` "the management page" → "the admin page"（ほかの13は "admin page"。この鍵は使われていないので、消すなら直さなくてよい。5-2）
- `ui:studio_on` "Studio mode" → "Studio Mode"（ほかの5つと OBS の表記）
- `ui:standby_return_paren` " (return to: {scene})" と `ui:banner_return` "Return scene: {scene}" → " (return scene: {scene})"
- `ui:window_exit` "Exit" と `ui:setting_option_quit` "Quit"（日本語はどちらも「終了」）→ "Quit" にそろえる
- `ui:settings_remove` "Remove"（カメラ）と `ui:src_delete` "Delete"（ソース・素材。日本語はどちらも「削除する」）→ "Delete" にそろえる（`settings_remove_camera`・`settings_removed_camera`・`settings_remove_pending`・`settings_remove_undo_camera` も）
- `ui:settings_local`・`m:mediamtx.missing` "directory" と `ui:setting_dir` "Log folder" → "folder"
- `m:source_files.io` "Cannot read or write source files. Check that the source-files folder can be written." → "Cannot read or write assets. …"（画面は "Assets"。"source files" はソースのファイルに聞こえる）。`m:source_files.duplicate`・`in_use` の "file" も "asset"
- `ui:editor_diagnostics` "Diagnostics"（「誤りの一覧」）→ "Problems"、`ui:editor_no_diagnostics` → "No problems"
- `ui:src_needs_repair` "Needs repair" → "Needs fixing"

### 4-7 回線の英語 "Connection"（好み）
- 鍵: `ui:links` 「回線」 / "Connection"（状態の見出し、下のタブ、小さな窓の行の頭）、`ui:src_line`
- 今の見え方: "Connection" の欄の下に、OBS の "Connected / Not connected"、上に "Disconnected from the app."
- 直す案: "Camera links"（タブは "Links"）
- 理由: カメラの回線と、OBS・本体との接続が、同じ言葉に見える

### 4-8 文末の「.」がそろっていない（できれば）
- 数えた結果: 日本語は「。」で終わるのに、英語に「.」がない鍵が 35。逆（英語だけ「.」）が 15（3-1 の日本語を直せばそろう）
- 案の決まり: **主語と動詞のある文には「.」を付ける。札・ボタン・見出しと、「Line 3, column 5: Invalid HTML syntax」の形の誤り（`m:template.*` のうち行と文字の位置で始まる 21）には付けない**
- この決まりで直す鍵（11。使われていない `m:sources.test_stream_started`・`m:sources.test_timeout` を除く）: `m:app.obs_url_pending`・`m:app.obs_url_missing`・`m:sources.test_streaming`・`m:sources.render_failed`、`ui:restarting`・`ui:window_start_failed`・`ui:window_restart_failed`・`ui:window_applying`・`ui:sender_manual`・`ui:src_saved`・`ui:console.password_unset`
- `ui:sender_copied` "Copied" はボタンの字なのでそのまま

### 4-9 引用符の形（好み）
- 今: 曲がった引用符（`ui:stream_start_scene` “{scene}”、`ui:src_confirmdelete`、`ui:*_regenerate_publish` の camera’s、`ui:sender_rtmp_hint` の app’s）と、まっすぐな引用符（`m:obs.stale_credentials` "{name}"、`ui:settings_restart_dirty` "Discard changes"、`ui:src_custom_invalid`）
- 直す案: どちらかにそろえる（まっすぐな方が、文の表を手で直しやすい）

### 4-10 日本語にない言葉が英語にある（好み）
- `ui:setting_binary_help` 「起動する MediaMTX の実行ファイルを指定します。」 / "Path to the MediaMTX executable to launch." は合っている。`ui:settings_local` の "Binary" だけが違う（2-8）
- `m:api.too_many_attempts` 「パスワードの誤りが続きました。」 / "Too many failed authentication attempts." → "Too many wrong passwords."（`m:api.wrong_password` は "Wrong password."）

### 4-11 config.yaml のひな形が、英語の本体でも日本語（できれば。決めてほしいこと H）
- 場所: `internal/config/config.go` の `defaultTemplate`。本体の言語で変わるのは cam1 の名前（「カメラ1」 / "Camera1"）だけ
- 直す案: 英語のひな形を足すか、コメントを短くして管理ページに任せる
- 理由: 英語の利用者には、初回のファイルのコメントが読めない

### 4-12 文の表を通らない文が画面に出る（できれば。コードの直し）
- 英語のまま出るもの（日本語の本体でも）
  - `internal/gui/window_windows.go` 51行 "Unable to create irl-live-keeper window"（窓を作れないときの確認の窓）
  - `cmd/irl-live-keeper/mode_windows.go` 69行 "irl-live-keeper: already running for this directory"
  - `cmd/irl-live-keeper/args.go` 32行 "restore-backup requires --cli"、18〜20行の引数の説明（"folder for config.yaml, logs and data" など）
  - `internal/app/initial_password.go` "password setup failed" "password setup unavailable"（初回のパスワードを決める画面の誤りになりうる）
  - `internal/gui/window_windows.go` 296行（「管理ページを開く」が失敗したときに、Go の誤りの文をそのまま窓に出す）
- 日本語のまま出るもの（英語の本体でも）
  - `{error}`・`{reason}` に入る内部の誤り: `m:switch.partial`・`m:switch.failed_detail` の {error}（`internal/obs/aux.go`「補助の接続が開いていない」、`convert.go`「OBS の応答がタイムアウト」など）、`m:obs.scene_list` の {error}、`m:obs.map` の {reason}（`wssession.go`「シーンの地図: …」）
  - 組み立てた例（実物を見たものではない）: "Part of auto standby failed: OBS の応答がタイムアウト"
- 直す案: 利用者に出る誤りは文の表の鍵にする。内部の誤りは英語にする（ログは英語だけの決め）

---

## 5. 使われていない鍵・ja と en で抜けている鍵

### 5-1 ja と en の抜け（なし）
- 鍵は `messages` 230・`ui` 403 で、ja と en の集まりは同じ。差し込み（`{name}` など）も全部の鍵で一致（`messages` は `internal/i18n/i18n_test.go` の TestCatalogs が見ている。`ui` は今回の点検で数えた）

### 5-2 どこからも使われていない鍵（できれば）
- `m:console.port_check` 「ポートの事前確認に失敗しました: {error}」（`internal/i18n/codes.go` の一覧にあるだけ）
- `m:sources.test_stream_started` 「配信が始まったのでテストを止めました。」、`m:sources.test_timeout` 「管理ページからの知らせが途切れたのでテストを止めました。」（本体は理由の名前 `stream_started`・`timeout` だけを送り、画面は `ui:src_stopped` を出す。`internal/web/simulation.go`、`app/sources-state.js` の applySourceEvent）
- `ui:scene` 「今のシーン」
- `ui:setting_publish_user`・`ui:setting_publish_user_help`（config に `publish_user` はない。ユーザー名はカメラの ID）
- `ui:setting_publish_pass_help`（`publish_pass` は欄として出ない。`setting_publish_pass` は確認の窓の行に出うる）

### 5-3 今の作りでは出ない鍵（好み）
- `m:config.lan`（「admin.lan が true のため、管理 API と管理ページを LAN に公開しています。…」）: 起動のたびにログへ英語で出すだけで、日本語の文は画面にも起動の表示にも出ない（`internal/app/app.go` 485行）。鍵を残すなら、鍵の名前（admin.lan、true）と「管理 API」を画面の言葉に直す。「LAN から開く」がオンの間、状態の「注意」に短い文を出すかどうかは別に決める
- `ui:setting_on_stream_start` 「配信開始時のシーン」、`ui:setting_cameras` 「カメラ」: 見出しとしては出ない。欄の誤りの中の鍵を欄の名前に置き換える所（`app/settings.js` の field）からしか引かれない
- `ui:src_values_camera` 「カメラ: {id}（{name}）」: 値の一覧のカメラの見出しは `cameraHeading`（「<名前>（<id>）」）を使う（`app/sources-state.js` の sourceValueGroups）。この鍵は ID が先で、v0.43 の形とも違う
- `ui:settings_reloaded` 「読み直しました。」: 「変更を捨てる」は下書きがあるときだけ出るので（v0.52）、いつも `settings_discarded` になる
- `ui:settings_group_common`・`ui:settings_group_camera`: カメラのページの、隠してある区分の並びにだけ入る
- 小さな窓の MediaMTX の行は状態の名前をそのまま鍵にする（`gui/model.go` の `t(v.MediaMTX)`）。`restarting` が来ると `ui:restarting` 「再起動しています。」（「。」付きの文）が行に入る。今の supervisor の状態は running・starting・down の3つなので出ない

### 5-4 ない鍵を引いている所（好み）
- `app/settings.js` の draw: シーン切替のページで `t('settings_group_switching')` を引くが、鍵がない。隠してある並びなので画面には出ない

### 5-5 整理（好み）
- `ui` の区分に、`messages` の形の名前の鍵が2つある（`ui:console.password_unset`・`ui:api.setup_local`）
- 同じ文の鍵: 「閉じる」が4つ（`menu_close`・`notice_close`・`phone_close`・`editor_close`）、「変更を捨てますか？」が2つ（`settings_discard`・`src_discard`）、「未保存」が2つ（`settings_unsaved`・`src_unsaved`）、「おすすめの幅」「おすすめの高さ」が2つずつ（`src_width`・`src_obs_width`）。害はない
- `config.validation_22` は欠番

---

## 言葉の表（用語集）

| 画面の言葉 | 意味 | 英語 | 今のゆれと、そろえる案 |
|---|---|---|---|
| 本体 | irl-live-keeper のプログラム | the app | 日本語はそろっている。ひな形の「本ツール」を直す（1-3） |
| 管理ページ | ブラウザで開く画面 | admin page | 「管理 API」→ 管理ページ（1-8）。英語の management page → admin page（4-6） |
| 管理ページのパスワード | 管理ページに入るパスワード | admin page password | 「管理パスワード」「管理ページパスワード」「管理 API のパスワード」→ そろえる（1-7） |
| 小さな窓 | Windows で出る本体の窓 | app window | 「窓」、small window / Window → そろえる（2-26） |
| 状態 | ページの名前と、その中の欄（OBS・待機・MediaMTX） | Status | そのまま |
| カメラ | ページの名前。カメラ1台の設定 | Cameras / Camera | そのまま |
| <名前>（<id>） | カメラの名前の形 | <name> (<id>) | 確認の窓の1か所が ID だけ（2-6）。名前なしは「カメラ N（<id>）」（1-12） |
| シーン切替 | ページの名前 | Scene switching | そのまま |
| 切替 | シーンを切り替えること（名詞） | switch / switching | 動詞は「切り替える」。例外の文だけ「切り替え先」 |
| 自動切替 | 回線を見てシーンを自動で切り替える機能 | Automatic switching | 英語の Auto switching → Automatic switching（4-4） |
| 回線 | カメラから本体までの映像の通り道の状態 | Connection | 英語を Camera links にする案（4-7） |
| 回線が悪い | LOW か DOWN | poor connection | 英語 bad / poor / failed → poor（4-2） |
| OK / LOW / DOWN | 回線の3つの状態 | OK / LOW / DOWN | そのまま |
| 回復 | 回線が良くなること | recovery | そのまま（シーンが戻ることは「復帰」「戻る」） |
| 待機シーン | 回線が悪い間に出す、共通のシーン | Standby scene | そのまま |
| 待機先 / 待機先シーン | シーンごとに決める、回線が悪いときの切替先 | Fallback scene | 「シーン別の待機先」→「シーンごとの待機先」（1-4）。英語 Standby target → Fallback（4-1） |
| 待機用 | シーンのカードの小さな字（待機シーンの印） | Standby scene | そのまま（v0.48） |
| 待機中（自動 / 手動） | 待機シーンか待機先にいる状態 | In standby (auto / manual) | そのまま |
| 手動待機 | 人がボタンで待機にすること。欄の見出し | Manual standby | 「待機 ON / OFF」を直す（1-5） |
| 待機へ切替 / 復帰 | 手動待機のボタン | Switch to standby / Return | そのまま |
| 戻り先 | 待機から戻るシーン | Return scene | 英語 return to / scene to return to → Return scene（4-6） |
| カメラのシーン | カメラのメディアソースがあるシーン | camera scene | 「監視対象」「監視シーン」→ カメラのシーン（1-11） |
| 非表示 | 回線が悪いカメラのソースを OBS で見えなくすること | Hide | 注意の文の「隠す」をそろえるか決める（1-2） |
| 配信開始 / 配信終了 | OBS の配信のボタン | Start streaming / Stop streaming | 「配信停止」→ 配信終了（1-6） |
| 配信中 / 配信停止中 | ヘッダーの札 | Streaming / Not streaming | そのまま（ソースのテストは「配信中 / 停止中」） |
| 送信先 | 配信アプリが映像を送る先（本体の URL） | Destination | 「送信用」→ 送信先（1-1）。英語 Publish → Destination（4-3） |
| 送信先のアドレス（この PC） | 送信先の URL に使う、この PC のアドレス | Destination address (this PC) | そのまま |
| アドレス | ホスト名か IP アドレス | Address | 起動の表示の「host」→ アドレス（2-29） |
| RTMP 受付ポート / SRT 受付ポート | MediaMTX が映像を受け付けるポート | RTMP / SRT receiving port | そのまま |
| OBS の読み取り | OBS が本体から映像を読むこと。設定の見出し | OBS read access | ひな形の「読み出し」→ 読み取り（1-3） |
| OBS 用 URL | OBS のメディアソースに入れる URL | OBS URL | そのまま |
| ソース | 本体が配るブラウザソース。ページの名前 | Sources | OBS のソースは「カメラのソース」「メディアソース」と言い分ける |
| メディアソース | OBS の、カメラの映像を出すソース | media source | そのまま |
| 素材 | ソースに使う画像 | Assets | 英語の file / source files → asset（4-6） |
| ひな形 | 新しいソースの本文の元 | Template | 誤りの文の「テンプレート」は別のもの（2-17） |
| 現在値 | ソースのテストで、本物の値を使う選び肢 | Current | 「今の値」→ 現在値（1-10） |
| 確認 | 確認の窓 | — | そろっている |
| 変更を捨てる | 保存していない変更を消すボタン | Discard changes | 「読み直す」の残りを直す（1-9） |
| 未保存 | 保存していない変更がある印 | Unsaved | そのまま |
| 作り直す | パスワード・QR を新しく作る | Regenerate / Create a new | 英語 Creating it again → Regenerating（4-5） |
| フォルダ | — | folder | 英語 directory → folder（4-6）。ひな形の「ディレクトリ」（1-3） |
| 同じ PC / この PC | 本体が動いている PC | the same PC / this PC | 「配信 PC」→ 本体を動かしている PC（2-21） |
| 注意 | 状態のページの、警告と知らせの欄 | Warnings | そのまま |

---

## ユーザーに決めてほしいこと

- **A. カメラの「送信用パスワード」の名前**（1-1・4-3）
  - 案1: 「送信先のパスワード」 / "destination password"（「送信先」にそろえる）
  - 案2: 「配信アプリ用のパスワード」 / "streaming app password"（誰が使うかで言う）
  - 案3: 「送信用パスワード」のまま（パスワードだけ例外にする）
- **B. 注意の文の「隠す」を「非表示」にそろえるか**（1-2）
  - 案1: 全部「非表示」にそろえる（ボタンは「非表示にしたカメラの映像をすべて戻す」）
  - 案2: 選び肢だけ「非表示」、文の中の動詞は「隠す」のまま（今のまま。v0.54 の文どおり）
- **C. 小さな注記の文末の「。」**（3-1）
  - 案1: 述語で終わる文には全部付ける（「保存すると削除します。」「OBS につなぐと選べます。」）
  - 案2: 欄の横・下の短い注記と、一覧の行の中の理由には付けない（今のまま。起動の表示とコマンドの文だけ直す）
- **D. 数字と助数詞の間の空白**（3-4）
  - 案1: 空けない（「8文字」「3行12文字目」）。差し込みのある文も同じ
  - 案2: 差し込み（数が入れ替わる所）の前後は空け、決まった数は空けない（「{line} 行 {column} 文字目」「8文字」）
- **E. 小さな窓の MediaMTX の行**（2-10）
  - 案1: 管理ページと同じ「接続中 / 未接続」
  - 案2: 小さな窓は「動作中 / 起動中 / 停止」のまま（起動の途中が分かる）。管理ページとは別と決める
- **F. 名前のないカメラと、初回の名前**（1-12）
  - 案1: 「カメラ 1」 / "Camera 1" にそろえる（初回の名前に空白を入れる）
  - 案2: 「カメラ1」 / "Camera1" にそろえる（名前なしの呼び方から空白を取る）
  - 案3: 今のまま
- **G. 待機先の英語**（4-1）
  - 案1: "Fallback scene"（"Standby" と並ばない）
  - 案2: "Standby target"（日本語の「待機先」に近い）
- **H. 英語の本体の config.yaml のひな形**（4-11）
  - 案1: 英語のコメントのひな形を足す
  - 案2: 日本語のまま（α版では直さない）
- **I. 「待機の状態（持ち主と戻り先）が消えます。」**（2-11。v0.19 の文を変えることになる）
  - 案1: 「待機中（自動 / 手動）の状態と戻り先が消えます。」
  - 案2: 今のまま
- **J. 「回復の継続 (秒)」**（3-6。v0.43 の並びの文の名前を変えることになる）
  - 案1: 「回復と判断するまでの秒数」（LOW・DOWN の欄と同じ形）
  - 案2: 「回復の継続（秒）」（括弧だけ全角にする）
- **K. 「保存を受け付けました。」「再起動を受け付けました。」**（2-29・4-6。日本語と英語 "Saving…" が違う）
  - 案1: 日本語を「保存しています。」「再起動しています。」にする
  - 案2: 英語を "Save accepted." にする（"Restart accepted." と同じ形）
- **L. 設定の欄の誤りの文を、画面用と config.yaml 用に分けるか**（2-1・2-2・2-19）
  - 案1: 分けない。どちらでも通る言い方にする（おすすめ）
  - 案2: 鍵を分ける
- **案のとおりでよいかだけ見てほしいもの**（決めを変えないが、好みが分かれる）
  - 1-10: 「今の値」→「現在値」（v0.54 の文は「今の値」）
  - 1-13: 人に見せる名前は「IRL Live Keeper」、コマンドとファイルは `irl-live-keeper`
  - 4-7: 回線の英語を "Connection" から "Camera links" にする
  - 4-9: 英語の引用符を、まっすぐな形にそろえる
- 前の監査（`2026-11-28-ui-ux-audit.md` の「ユーザーの決め」）で決まったこと（本体・確認・捨てる・切替・アドレス・ボタンは動詞・「〜しますか？」と「はい」「いいえ」・配信開始 / 配信終了）は、ここでは聞いていない

---

## まとめ

**件数**（1件は1つの指摘。同じ形のものは1件にまとめ、鍵を並べた）

| 分類 | 直したい | できれば | 好み | 計 |
|---|---|---|---|---|
| 1. 決めた言葉と違うもの | 7 | 3 | 3 | 13 |
| 2. 分かりにくい・誤解される文（2-7 は欠番） | 9 | 17 | 2 | 28 |
| 3. 文の形（3-11 は直す所なし） | 0 | 7 | 3 | 10 |
| 4. 英語 | 4 | 5 | 3 | 12 |
| 5. 使われていない鍵・抜け（5-1 は抜けなし） | 0 | 1 | 3 | 4 |
| 計 | 20 | 33 | 14 | 67 |

- この文書で名前を挙げた鍵は 220 あまり（文の表は 633。`m:template.*` のようにまとめて書いたものは1つと数えた。「そのままでよい」と書いた鍵も含む）
- コードを直すもの（文の表だけでは直らない）: 2-6、2-18、2-19、2-27、4-12、config.yaml のひな形（1-3・4-11）、小さな窓の行（2-10・3-6）

**直す順の案**
1. **決めてほしいこと A〜L を先に決める**（1-1・1-2・3-1・3-4・2-10・1-12・4-1・4-11・2-11・3-6・2-29・2-1・2-2・2-19 がこれを待つ）
2. **α版の前に直す（直したい 20件）**
   - 古い言葉: 1-1、1-4、1-5、1-6、1-7、1-9、1-3（ひな形）
   - 画面に鍵の名前が出るもの: 2-1、2-2、2-3、2-8、2-9
   - 文が崩れているもの: 2-4、2-5、2-6、2-19
   - 英語: 4-1、4-2、4-3、4-5
3. **そのあとまとめて直す（できれば）**: 言葉のそろえ（1-2、1-8、1-11、2-10〜2-17、2-20〜2-26、2-28）→ 形のそろえ（3-1、3-3〜3-8、4-4、4-6、4-8）→ コードの直し（2-18、4-11、4-12）→ 使われていない鍵を消す（5-2）
4. **好み**は、ほかの直しで同じ鍵を触るときに合わせて直す
5. 直したあと、spec の14章に、決めた決まり（「。」、数字の空白、名前の「」、英語の言葉）を足す。文の形の決まりは、試験で見られるもの（半角の括弧、「。」のあとの空白、使わない言葉）を `internal/i18n` の試験に足すと、戻りを防げる
