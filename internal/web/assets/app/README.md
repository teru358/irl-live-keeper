# 管理ページ

状態は store.js の入れ物に集め、get / update(fn) / subscribe を通して扱う。
get は凍結した値を返す。購読通知と描画は queueMicrotask でまとめる。
画面は状態を受け取って lit-html の html を返す関数。root ごとの try/catch で描画の失敗を隔離する。
要素を ID で探して内容を書き換えない。root の取得、スクロール、フォーカスなどの DOM 操作だけを境界に置く。
notice / senderNotice は操作の知らせ、status は SSE の状況専用。SSE は知らせを変更しない。
events.js と api.js と store.js は DOM 非依存。

summary.js はヘッダー下の要約の札（番号と状態、LOW は kbps。名前は読み上げ用）と、横に送る行の端の影（data-edge）を担当する。
初回のパスワードの画面は novalidate で、ブラウザ自身の誤りの泡（入力のたびに出入りする）は使わない。login-state.js（DOM を持たない）の setupProblem が「パスワードを決める」を押したときに調べ、誤りは `#login-error` に1回だけ書く。入力や消去では書き直さず、形が正しくなったときに1回だけ消す（typed）。
shell.js はログイン・初回パスワード・メニュー・ベル（言語の切り替えはない。言語は config の language だけで決まる）、settings.js は設定と再生成の確認窓、phone.js はスマホ用リンクを担当する。
入力値と未保存の基準、欄のエラー、操作の知らせは各 store に保持する。入力には live() を使う。
SSE は設定の状況と保存済み値の再取得だけを扱い、操作の知らせを変更しない。
Node テストは assets 外の jstest に置く。Go から Node を自動起動せず、開発時に明示実行する。
spec（`docs/superpowers/specs/2026-11-20-stage2-design.md` v0.35）の5章に従う。

## つなぎ直し

events.js の openStream は EventSource を包む。ブラウザは本体が止まっただけなら自分でつなぎ直す（readyState が 0）が、
本体のプロセスを起動し直すとセッションがなくなり、`/api/events` が 401 を返して EventSource は閉じる（readyState が 2）。
閉じたら、間をあけて `request('status')` を試す。401 なら request がログインへ移す。通ればつなぎ直す。それ以外の失敗は、また間をあけて試す。
状態のページ（connectEvents）とソースのページの SSE（sources.js）が同じ道を使う。OBS に入れるソースのページ（assets/source.js）は認証がなく、別。

## エディター

editor.js の mountEditor(container, {value, names, files, onFiles, label, t, onChange}) は Promise でエディターを返す。
ソース編集を開いたときに呼ぶ。この呼び出しまで CodeMirror は読み込まれない。
names は値の名前の文字列配列、files は素材の一覧を返す関数、onFiles は落とされたファイルを受ける関数、
label は翻訳済みの欄名、t は既存の UI 文の表を読む関数。
lit-html は空の安定した入れ物（同じテンプレート位置の div）だけを描き、その子を描かない。描画後に mountEditor を呼ぶ。
同じ要素では同じ部品を返す。画面を閉じるとき destroy()、作り直すときは再び mountEditor を呼ぶ。
入力途中の setValue は避ける（IME のイベントは CodeMirror 標準のまま）。

返り値: setValue(text)、insert(text)、insertAsset(name)、setErrors([{line, column, message}])、destroy()、view。
差し込みは、人がカーソルを置いたあとは選択範囲を置き換え、未選択ならカーソル位置に入れる。まだ置いていないときは末尾に入れる。
insertAsset の形は source-body.js の bodyAssetInsertion が決める。`<style>` の外は `<img src="/source/files/名前">`、
`<style>` の中の規則の中（declaration）と、コメント・文字列・@keyframes の直下は `url("…")` だけ、規則の外（rule）は `.image { background: url("…") no-repeat; }`。
その場所は cssContext が、カーソルの前の CSS から数える。
message は API が翻訳した文を渡す。line/column は1始まり、column は Unicode 文字単位。
エラーは現在の文書に対応するプレビュー応答だけを渡し、編集後には setErrors([]) で古い印を消す。
CodeMirror の言語は本文用の template-lexer.js だけで、CSS 用の @codemirror/lang-css は読み込まない（vendor には残してある）。

## ソース

ソースの編集は previewError / editorError / editorNotice を持ち、一覧の notice と分ける。
sources の SSE によるテスト解除の案内は testNotice に置き、操作の知らせは上書きしない。
回線の状況のテスト（sources-state.js の simulateOf）は、自由の JSON が読めないとき、文の表の文（src_custom_invalid）で例外を投げる。
プレビューは sandbox="allow-same-origin" の iframe に保持する。reconcile.js の updateRendered で文字列・DOMParser の木を再検査し、検査を通った本文を共通の reconcile で更新する。
HTML の規則（html_rules.json）は rules.js の loadRules が読む。失敗したら間をあけて取り直す（source.js と同じ）。
素材を上げるのも request を通す。request は FormData をそのまま送る（Content-Type はブラウザに任せる）ので、401 でログインへ移る。
URL のコピーは clipboard.js の copyValue（clipboard API、だめなら execCommand）で、カメラの送り先のコピーと同じ部品を使う。

## 設定

settings.js は cameras / switching / settings のページごとに独立した store と確認窓を持つ（switching は spec v0.52 の「シーン切替」。`#switching`、`#switching-panel`・`#switching-confirm`。固定の並びの欄 `switchingLeaves` を1つずつ描き、区分の切り替えはない）。
GET の field_locations が項目の所属を決め（page は cameras / switching / settings、どのページにも出さない値は `config`。送信先のアドレスの指定と送信先のポートがそれで、config.yaml だけで変える）、settings-pages.js の projectPage で送る値を絞る。config.yaml の `stream.publish_host` に書いたアドレスは、カメラのページの「送信先のアドレス」の候補の先頭に並ぶ（この説明は画面に書かない）。
settings-pages.js の rebaseDraft は新しい保存済み値へ差分を当て直し、カメラは id で照合する。裏の読み直し（load(true)）は、取得の間に入力があっても、
その下書きを新しい値へ当て直す（settings-flow.js の applyLoaded）。
keeper-settings-refresh で、保存したページでないほかのページがハッシュを更新する（すぐ反映のときだけ。保存したページは自分で読む）。
再起動して反映のときは読みに行かず、status の apply が applied か reverted になったとき（connection.js の reloadAfterApply）に、両ページの設定と送り先を読み直す。
設定ファイルの版 `settings_rev`（`{boot, n}`）で、OBS での改名に追従する（SI-19）。
- 出し方: `/api/status`（SSE の status も同じ）と `GET /api/settings` に同じ値で出る。n は通常の保存と、シーンの改名が config.yaml に書けたときだけ進む。boot は本体のプロセスごとに違う短い文字列。
- 比べ方: 改名は `keeper-settings-refresh` も apply の変化も起こさないので、3ページ（cameras / switching / settings）は status のたびに、ページの持つ設定の版と比べる（settings-session.js の `noteRev`。settings.js の `keeper-status` の最後で呼ぶ）。状態の版が新しい（boot が同じで n が大きい、または boot が違う）ときだけ `load(true)` で裏の読み直しをし、下書きは `rebaseDraft` で当て直す。同じ欄を触っていたら「ほかの保存で変わった項目の下書きを取り消しました」が出る。設定がまだなければ何もしない（開いたときに読む）。
- 読み直しの回数: 読んでいる間は重ねず、読み終わりにもう一度比べる。数えるのは、応答が届いたのにまだ版に届かなかったときだけで、同じ版につき2回まで（settings-flow.js の `createRevWatcher`。本体が見せない boot などで読み続けない）。通信に失敗した読み直しは数えず、すぐには読み直さない。次の status が来たときにもう一度読む（status 1回につき読み込みは1回まで）。ページを閉じて捨てた応答は数えない。
- 古い応答: 読み込みに要求順の番号を付け、`data` に入れた応答の番号を覚える。同じ boot で n が小さい応答、または boot が違い要求の番号が小さい応答は古いので、`data` を上書きしない。裏の読み込みは捨てる。「読み直す」や保存のあとの通常の読み込みは、その場でもう一度だけ読み直してその結果を使い、それでも古ければ入れずに `false` を返す（`busy` や知らせは今のまま）。
- 古い本体: `settings_rev` のない本体・応答では何も変わらない。
- 確かめの窓: 開いている間の改名は窓の中身（payload のハッシュ）を変えないので、保存は今どおり 409 `settings.hash_conflict` で止まる。
- シーンの選ぶ欄とコレクションの欄の `option` は、種類と名前から作ったキーで1つの `repeat` にする（scene-field.js の `optionKeys`・`sceneOptions`、collection-field.js の `keyedCollectionOptions`。同じ名前が2つあれば何個目かもキーに入る）。同じ位置で名前だけ替わった `option` を使い回すと、`select` の値が空になる。固定の選択肢（`choices`）は変えない。
status の OBS の接続（store の obs）は、設定のシーンの選ぶ欄に要る。OBS がつながったら、ページに設定があればシーンを読み直す（applyStatus、sceneReadNeeded）。
keeper-draft はメニューの印だけに使う。「直前の保存を取り消す」はない（窓の「元に戻して再起動」と --cli restore-backup だけ）。
「本体を再起動する」は、そのページに下書きがあれば断り、知らせを出す（restartBlocked。パスワードの作り直しと同じ形）。再起動だけの確かめの窓は「設定は変わりません」と出し、保存済みの基準は変えない。
別のページの項目の誤りが返ったときは、その誤りを keeper-field-errors でそのページの store へ渡してから、そのページへ移る（settings-flow.js の receiveErrors）。
設定の読み込みの失敗は「保存していません。」を付けない。保存と確かめの失敗は付ける。
connection.js は接続・知らせ・読み直しの DOM を使わない部品（isOnline、setNotice、createSenderLoader など）、
settings-flow.js は設定ページの失敗・読み込み・状態・保存の終わり・変更なしの判定（Node で偽の部品を渡して試せる）。
api.js の request は、応答のない失敗（fetch の TypeError）を文の表の「本体につながっていません」の文にして network を立てる。
network の知らせは、つながり直したとき（keeper-reconnected）に消す。知らせは、別のページへ移ったとき、同じ欄の次の操作を始めたとき、
元の状態が終わったとき（例: OBS のテストの解除の知らせは配信が止まったとき）に消す。
カメラの送り先は main.js が状態を持ち、settings.js の空の安定した入れ物を root として描く。
パスワードの目のボタンは eye.js の passwordEye が1つだけ持つ（shell.js、settings.js、main.js が使う）。
パスワードを見せている間は普通の文字の欄になり、日本語入力（IME）を切る標準の方法がない。管理ページのパスワードの欄（ログイン、初回、設定の `admin.password`）は、ime-guard.js が変換の確定（compositionend）を見て、全角の英数字と記号は半角に直し、かなや漢字は取り消して `password_ime` の文を出す。貼り付けは見ない（`config.yaml` に書いたほかの文字のパスワードでも入れるように）。OBS のパスワードは OBS で決めるものなので、対象にしない。

## 確認の窓と配信のボタン

確認の窓は confirm-dialog.js が決める（DOM を持たない）。confirmSpec が題（「〜しますか？」）、題の下の行、「はい」の色（消す・捨てる・本体の再起動は赤の `.btn.stop`、ほかは青の `.btn.primary`）、開いたときのフォーカス（赤は「いいえ」）を返す。色とフォーカスは別に決められる（`tone`: 'stop' / 'primary'、`focus`: 'yes' / 'no'。指定がなければ `danger` に従う）。配信終了は青の「はい」でフォーカスは「いいえ」（配信のボタンと同じ青）。confirmContent が中身、showConfirm が showModal・最初のフォーカス・閉じたあとの元のボタンへの戻しを担当する。
Escape は「いいえ」と同じ。ブラウザの `confirm()` は使わない。1つの質問だけの窓は confirm.js の askConfirm(spec, opener)（true なら「はい」）。
設定とカメラの窓（`#settings-confirm`、`#cameras-confirm`）は要素を残し、同じ中身と同じ決め方（settings-state.js の confirmationSpec）を使う。
元のボタンは忙しい間 disabled になるので、押した時点で控え、使えるようになってから戻す。
ソースのページを離れるときの確認は答えが遅れて来るので、keeper-before-page を先に止め、「はい」のあとで keeper-navigate をもう一度出す。
配信のボタンは stream-control.js（状態の画面の「配信開始」「配信終了」の1つ。OBS 未接続は押せず理由を出す。配信開始の窓に on_stream_start のシーンを出すため、押したときに settings を読む）。
カメラの「削除」はカードを残す。削除する下書きから外し（dirty、保存はそのまま動く）、保存済みのカメラは settings-state.js の removeCamera / undoCameraRemoval / cameraCards で「保存すると削除します」と「取り消す」のカードにする。

## 文言（S2-92）

文の表（`internal/i18n/locales`）の言葉は、本体・確認・捨てる・切替・アドレス・OBS の読み取りにそろえる。ボタンは動詞（保存する・削除する・編集する・コピーする）。追加と、確認の窓の「はい」「いいえ」は変えない。
`confirmationDanger`（settings-state.js）は、カメラを消す保存と、配信中に本体を再起動する操作（再起動、再起動して反映の保存、再起動を伴う作り直し）を赤にし、開いたときのフォーカスを「いいえ」に置く。配信していなければ青。警告の行（`settings_stream_warning`）と同じ条件。
項目の名前と説明は `settingText(t, path, key, suffix)`。ふつうは `setting_<最後の名前>` だが、同じ名前で意味が違う `specificSettings`（obs.port、admin.port、obs.password、admin.password、on_stream_start.enabled）だけは `setting_<パス>` を使う。
「＊ 保存すると本体が再起動します」は、1ページに1回だけ、項目の並びの下に出す（印は `settings_restart_mark`）。カメラの保存で config.yaml のコメントが消えることは、保存の確認の窓の行で言う。
ソースの保存の誤りは、理由ごとの鍵（`sources.title_empty`・`title_long`・`size_range` など）で返る。表示名の誤り（`title_empty`・`title_long`）だけ「表示名」の欄の下に出す。URL に使う `name` は欄にせず、新しく作るときに本体が `src-` と6文字で決める。
OBS につながっていないとき、状態の画面のシーンの欄は「OBS の設定を開く」を出し、`keeper-settings-group`（設定の区分）と `keeper-navigate` で設定の「OBS」へ移る。

## 移り方とスマホのメニュー（S2-93）

navigation.js（DOM を持たない。window と要素は渡す）が、ページの URL・移ったあとのフォーカス・スマホのメニューを決める。
今のページは `location.hash`（`#status`・`#cameras`・`#switching`・`#sources`・`#settings`。空や知らない値は status）。人の操作の移りは `pushState` で履歴を積む（`pushState` は何も起こさない）。
戻る・進む・手で書き換えたハッシュは `popstate` / `hashchange` で読み、書かない。同じページは積まない。読み直しや言語の切り替え（`location.reload()`）でも、ハッシュが残るので同じページに戻る。
最初のページは shell.js が store の初期値に入れ、各ページが `keeper-page` で読み込むので、全部を組み立てたあとに main.js が `shell.start()` で `keeper-page` を出す（初めの読み込みではフォーカスを奪わない）。
`keeper-before-page` の拒否（ソースの編集に下書きがあるとき）は、戻る・進むの場合、すでに URL が動いているので、今のページのハッシュへ `replaceState` で書き戻す。「はい」のあとの `keeper-navigate` は、人の操作として積む。戻るを断った履歴の項目は、今のページのハッシュに書き換わる（その1つ前の項目へは、もう一度戻るで行く）。
ソースの編集の画面（新しく作る・編集する）は URL にしない。読み直すとソースの一覧に戻る。編集の画面で「戻る」を押すと、前のページへ移る（下書きがあれば確認）。
移ったあとは、移った先の最初の見えている `h2` に `tabindex="-1"` を付けて `focus()` する（shell.js の `focusPage` が、描画のあとに1回だけ）。ソースの「新しく作る」「編集する」「一覧へ戻る」のあとも同じ（sources.js）。メニューのボタンへの戻しのあとに、見出しがフォーカスを取る。
スマホのメニューは `<dialog id="sheet" aria-label="メニュー">` を `show()` で開く（`showModal()` ではない。「メニュー」のボタンがヘッダーにあり、開いている間は「閉じる」として押せなければならないため）。開くと、後ろの `#summary`・`#admin`・`#tabs`・`#login-root` を `inert` にし、今のページの行へフォーカスを移す。Escape で閉じ、最後の行から Tab で「メニュー」のボタンへ戻り、閉じたらボタンへフォーカスを戻す。広い画面（900px 以上）になったら閉じる。
ヘッダーの高さは `--top-h`（65px）の1つ。貼り付く要約・メニューの上端・`scroll-margin-top` が使う。押す所は 44px 以上（details の見出し、`.seg button`、スイッチ 48x44、「メニュー」、目のアイコン）。スイッチは入力そのものが 48x44 の箱で、溝と丸は `::before` / `::after`。
押せないスイッチは薄く、`cursor:not-allowed`。ソースの「OBS にも反映」は、押せない理由（テストの状況を選んでいない / 配信中）を `obsSwitchState`（sources-state.js）の鍵で下に出し、`aria-describedby` でつなぐ。

## 見た目（S2-94）

色は `style.css` の変数で決め、字は地（`--bg`）と面（`--surface`）の両方で比 4.5 以上、入力欄の枠（`--field-line`）は 3 以上（`jstest/s2-94.test.mjs` が CSS から計算して確かめる）。字に `opacity` はかけない（帯の目盛りの線は色で薄くする）。
見出しは、ページの題（h2）が 20px、区分（h3）が 17px、カメラのカード（h4）が 16px。状態の画面の小見出しは 15px の補助の色のまま（`#status h2`）。
保存の行は save-bar.js の `saveBar`（DOM を持たない）。3つのページで同じ場所、「保存する」「変更を捨てる」の順。この2つのボタンと「保存していない変更があります」は、下書きがある間だけ出す（v0.52。下書きがないときは知らせだけ。知らせの字は `--fs-4`）。下書きか知らせがある間は画面の下に貼り付く（`position: sticky`）。知らせは行の中のボタンの上。「本体を再起動する」は `restartZone` で線の下。「パスワードを作り直す」は、その欄の下（settings.js の `regenerate`）。
操作の誤りは操作の近く: 状態は main.js の `notice(e, place)` の place（`ops` は「注意」の節、`scenes` はシーンの節、空は上）。ログインはカードの中のボタンの上（`#login-error`、入力欄に `aria-describedby` と `aria-invalid`）。ソースの編集の誤りは「HTML 本文」の見出しの下。
状態の「注意」は、注意か操作の誤りがあるときだけ出す。「非表示にしたカメラの映像をすべて戻す」は「状態」の欄（OBS・待機・MediaMTX）の下の、字だけの小さなボタン（`.btn-text`）。OBS の接続の案内（`obs-guide.js`。`/api/status` の `obs.password_set` が false で、OBS が未接続のときだけ）は、状態の画面の一番上（`#obs-guide`）。「送信先」はカメラの名前の行の右の字だけのリンク（`<a href="#cameras">`、44px）。
ソースのプレビューの箱は、おすすめの幅と高さの比（`previewRatio`）。左右の分割では `position: sticky`。

## アイコンと見た目の変数

icons.js の icon(name, cls) が、下のタブ（cls は `ti`）とメニュー（`ni`）の SVG を返す。eye.js と同じ 24 の枠、線の太さ 2、currentColor、`aria-hidden`。外部のアイコンの集まりは使わない。
style.css の `:root` に、角（`--r-*`）、文字（`--fs-*`）、余白（`--s*`、4 の倍数）、z-index（`--z-*`）、高さ（`--h-*`）、選んでいる印の太さ（`--sel`）、乗せた・押した見た目の重ね（`--veil-*`）、フォーカスの輪（`--focus`）を置く。カードは1つの規則（`--card-pad`）。

## カメラのページの畳み方（S2-100）

camera-fold.js（DOM を持たない。html は渡す）が、共通の設定・カメラのカード・カードの中の切替の開き方（store の `fold`）と、畳んだ見出し・カードの並びを決める。送り先は main.js が描き、開き方はその要素の `open` に任せる。
共通の設定は `<details>` の1つ（v0.52 から回線の判定のしきい値だけ。部分が1つなので小見出しはない）、カードは `<details>`。`summary` の中に押せる物は入れない（削除は中の底、「取り消す」は畳まないカードの中）。
始めは全部を畳み、カメラが1台ならそのカードを開く（最初の読み込みだけ。initFold）。開き方は下書きと同じ store に持つので、ページを移っても保たれ、読み直すと始めに戻る。
自分で開くとき: 「送り先 ›」（main.js の goSender が keeper-camera-open を出し、カードと送り先を開いてそこへ送る）、保存の誤りと欄の誤り（settings-flow.js の failureState / receiveErrors が openFieldFolds を呼び、そのあと focusSettingError がフォーカスする）、「追加」（add がカードを開く）。
「未保存」の印は、カードは保存済みの行との違い（新しいカードも）、共通の設定は switch（しきい値）の違い（commonUnsaved、cameraUnsaved）。送り方は status の protocol、なければ送り先が先に出すほう（RTMP が使えれば RTMP）。
カードの中の順は cardKeys（名前、回線が悪いときの動き、切替）、そのあと送信先、線で区切って底の右に「削除する」。ID は見出しの横の小さな字。切替と送信先は同じ `.fold`。
600px 以上で、数の欄とスイッチ（`.settings-field.compact`）を2列（900px 以上は3列）にする。`<section>` は広い画面で block に固定されるので、共通の設定の部分は `<div>`。

## 手動の待機のボタン

standby-control.js（DOM 非依存）が、操作の節の1つのボタン（`#manual-button`。持ち主が manual なら「復帰」＝`standby/off`、none / auto なら「待機へ切替」＝`standby/on`）の名前・押せるか・理由・説明の行と、シーンのタブの帯（状態と戻り先の名前の字だけ。ボタンはない）を決める。
OBS 未接続・配信していないときは持ち主を問わず押せず、none では今のシーンが監視対象（`obs.scene_class` が monitored）のときだけ押せる。押せない理由は `#manual-reason`（`aria-describedby`）。
断りの理由は API の `reason`（`api.invalid` の中の `api.reason_*`）で見分け、切替の途中（`api.reason_switch_in_process`）は専用の文を出す。

## シーンコレクションの門

OBS のシーンコレクションが未指定（unset）か設定と違う（mismatch）あいだは、カメラ・シーン切替・ソースの3ページを開けない（`status.obs.collection_state`。未接続・古い OBS・一致、状態を送らない古い本体は開ける）。
判断は DOM を持たない `collection-gate.js` に集める。

- `collection-gate.js`: 状態の判定、ナビの理由、`gateReaction`（開いているページを閉じるか）、`createGate`（`keeper-status` と `keeper-collection-locked` を受け、「状態」へ尋ねずに移し、`keeper-collection-closed {from, notice}` を出す）。
  ページは `from` が自分なら下書きを捨てる（settings.js は読み直し、sources.js は `leaveEditor`）。「状態」のページは `notice` が真なら知らせを1回出す（ベルには入れない）。`#cameras` を直接開いて最初の status で閉じるときは、知らせなし。
  `collection_setting` が変わったら、開いているカメラ・シーン切替のページも同じに閉じる。
- ナビは灰色（`aria-disabled`、理由の文）。移動は `before` が断る。閉じるときだけ `router.go('status',{force:true})` で `keeper-before-page` を飛ばす。
- サーバーが `collection.locked`（409）を返したら、api.js が `keeper-collection-locked` を出す。エラーの欄には書かない（`setNotice`、設定・ソースの失敗の処理が無視する）。
- 「状態」のページは、待機・復帰、シーンのカード、「すべて戻す」を押せなくして理由を出す。配信の開始・停止は押せる。
- `collection-guide.js`: 「状態」のページの上の案内。未指定は強い色の注意（OBS につなぐ、またはコレクションを選ぶ）、不一致は文と2つのボタン（OBS を戻す、設定を変える。それぞれ確かめの窓）。
  同じ文を「注意」の一覧から外す（`visibleWarnings`。ja・en の文は messages の表と同じ文で、試験で比べる）。
- `collection-actions.js`: ボタンの動き。「OBS を戻す」は `POST /api/obs/collection`、設定を変える・初回の案内の選びは「設定」のページの保存の道（`GET /api/settings` で hash を読み、`PUT /api/settings`）。
- `collection-field.js`: 「設定」のページのコレクションの欄（つながっていれば OBS の一覧から選び、そうでなければ名前を打つ）と、対象を変える保存の確かめの窓の文。
- `settings-session.js`: 設定のページの読み取り・プレビュー・保存と、世代（epoch）。ゲートがページを閉じると `discard()` が、確かめの窓を閉じ、下書きと保存用のデータを通信の前に同期で捨て（`discardDraft`。読み取りが失敗すれば「未読」のまま。開くと読み直す）、世代を進める。閉じる前に出した読み取り・プレビューの応答は世代で捨て、古い世代の窓の「はい」は何も送らない。
- サーバーが `collection.locked` を返したときは、新しい status が来るまで、ナビ・履歴・`keeper-navigate`・直接の URL のすべての移動を止める（`createGate` が仮の門 `provisional` を保つ）。閉じて「状態」へ移したら、ページの先頭へ戻す（知らせが隠れないように）。

## ベル（お知らせ）

bell.js は上部のバーのベルと吹き出しを担当する。DOM も lit-html も持たず、描画関数（html）・アイコン・window の入口は渡される。
数は status の `notices.unread`（「9+」は10件から）。ベルの名前には本当の数を入れる。吹き出しは続いている状態を上に、できごとを新しい順に並べる（本体の並びのまま）。
「●」は、開いた時点の `notices.seen`（と、送ったばかりの番号の大きいほう）より新しいものにだけ付く。
開いたとき、表示した中の最大の番号を `POST /api/notices/seen`（`{"upto": 番号}`）で送り、開いている間に新しいものが届いたら閉じるときにもう一度送る（createBell）。
新しいお知らせが届いても吹き出しは自動で開かず、数字だけが変わる。Esc・外を押す・もう一度ベルを押すで閉じ、開くと吹き出しへ、閉じるとベルへフォーカスが動く。
送った番号は「受け付けられた最大」と「送信中」に分け、失敗した番号だけを送信中から外す（過去の値へ戻さない）。本体の番号が戻ったとき（status の latest が送信済みより小さい。再起動・ファイルの消失）は、送信の記録と「●」の基準を捨てて本体の今の値から始め直す（status が遅れて来ただけなら、同じ番号をもう一度送るだけ。本体は max(seen, min(upto, latest)) で持つので seen は下がらない）。限界: 戻りを見つけられるのは、このページが送った番号があるときだけ。別のブラウザで全部を既読にしていて、このページが何も送っていなければ、戻ったとき開いている間の「●」が出ないことがある（ベルの数は本体の unread なので正しく、閉じれば送られ、次に開けば正しい）。本体の番号が戻るのは、お知らせのファイルが消えた・壊れたときだけ。
bell-host.js は shell の store・window・document とつなぐ部分（keeper-status、Esc、外を押す、メニューとの排他、描画後のフォーカス）で、偽の DOM で試験できる。メニューとベルはどちら側から開いても、もう一方が閉じる。
関係するページへのリンクは settings と switching だけ。シーン切替のページがコレクションの門で閉じている間は出さない。
操作の欄のエラー（notices.js の visibleError）は、`last_error.notice_id` が `notices.seen` 以下なら出さない。閉じる印（localStorage）とベルの既読は混ぜない。
display-pref.js の browserStorage は localStorage を取る所から try で囲み、使えない環境でも自動の色で描く。display-pref.js は「このブラウザの表示」（色の設定: 自動・ライト・ダーク）で、設定のページの「管理ページ」の欄にある。下書きと保存のボタンの外で、押すと localStorage に保存してすぐ効く。
