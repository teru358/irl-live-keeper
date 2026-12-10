# core「お知らせと既読」の表 — SI-10

- 版: v0.2（2026-12-10）。実装前の設計案。製品コード・試験は変更せず、commit しない。
- 正: [spec v1.04](../specs/2026-12-09-scene-identity-design.md) §6.1〜6.4、§8、§9「お知らせ」、§10 の決め2・4。
- 範囲: [task 表](2026-12-10-scene-identity-tasks.md) SI-10。API と app の世代への配線も含む。
- SI-11 はベル、開閉時の送信、操作欄の抑止、窓の件数、表示・言語切替。SI-17 は改名の書き込み結果からの通知生成。

## 決めた細部（spec が指定していない部分の案）

| 案 | 決め・理由 |
|---|---|
| NT-D01 | ファイル版は1。`latest` は割り当て済み番号の最高水位で、項目の削除では下げない。番号は正の uint64、0 は未発行・未読カーソルの初期値 |
| NT-D02 | 20件はできごと全体の上限。条件は別枠で、分からない間の記録も残す。できごとは id の古い順に追い出す |
| NT-D03 | エラーの「続いた」は、直前のできごとが同じ Code＋Values のエラーであること。条件の更新・既読・publish は連続を切らず、別のできごとは切る。Source は比較に含めない。external.detail の先頭の日付・時刻は比較鍵から除く（表示・保存する原文は保つ）。switch.partial / switch.failed_detail の error は実装の初めに実際の文を見て、要求ごとに変わる部分があれば同様に正規化する |
| NT-D04 | Code＋Values はキー順に依存しない正規形で比較。Msg の入れ子と Msg の配列を型付きで保存・復元する。翻訳済み文字列や行番号で同一性を決めない |
| NT-D05 | 条件キーは「条件種別＋意味のある値」。未指定は値なし、不一致は current/setting、シーン注意は name と理由に必要な値。対象の別名だけを隠れたキーに追加しない |
| NT-D06 | シーン注意は候補を名前ごとに集め、直せなかった→引けない→OBS にない、の順に1件選ぶ。書込失敗は値なしの独立した1件で、この集約の外。同順位は正規形の辞書順。役割・行番号の差で増やさない。空の待機名は対象外 |
| NT-D07 | 条件の at は初出時刻。未知への移行・再表示・既読では更新しない。できごとは新規発生時刻、エラーをまとめたときは今回の時刻。UTC の RFC3339Nano で出す |
| NT-D08 | items は条件を id 降順、その後できごとを id 降順。page は画面の識別子（settings/switching、関係なければ空）。閉じたページへのリンクの抑止は SI-11 |
| NT-D09 | 既読 API 成功は 200 `{"ok":true}`。upto は0以上の整数 uint64 とし、小数・負数・範囲外・欠落・null・文字列を400にする。未知フィールド・余分な JSON も400、本文上限4096 bytes |
| NT-D10 | 読めない記録は空から開始し、警告は status とログにだけ出す（ベルへの再帰通知を作らない）。壊れたファイルは `.broken` に退避。退避失敗も警告して起動は続ける |
| NT-D11 | 保存は最新 revision の全体置換、通常は最大1秒に1回、失敗時は5秒後に再試行。最終保存は間隔制限を外し、進行中I/Oの待ちを含む合計2秒まで数回再試行する。上限なら Error ログ1行で Run を戻す。未保存の最新全量は app 共通の保存容器に残し次世代に渡す（Q2） |
| NT-D12 | legacy の間は未指定も未知（番号を保ち並べない）。現在名不明も不一致は未知。unknown collection は status の `obs.collection_unknown` だけとする（Q1） |

## spec への質問の決定

| 質問 | 採用する決め（末尾に spec 追記案） |
|---|---|
| Q1 | 不一致は非legacyで接続中かつ現在名が読める間だけ分かる。legacy中は未指定も未知として番号を保ち並べない。obs.collection_unknown は status のみ |
| Q2 | 最終保存は合計2秒の最善の努力。失敗はログに出して終了する。再起動して反映では未保存内容をメモリで引き継ぎ、旧世代の遅延書込を捨てる。プロセス終了後の再起動では未保存分を失いうる。強制終了・電源断では直前1秒分を保証しない |

## 現行コードと責務の置き場所

| 現行 | SI-10 の設計上の変更箇所（この文書では実装しない） |
|---|---|
| `internal/core/core.go` New/Run/loop、`snapshot.go` publish | New の最初の publish より前に読む。ループ所有の noticeState と seen 要求口を持つ。publish のエラー検出・条件更新後に notices の写しを公開する |
| `snapshot.go` noteSwitcherError/noteMediaMTXError/offerError | 既存の発生検出を使う。同じ Snapshot の再読は発生としない。新しいエラーをできごとに入れ、選ばれた last_error に notice_id を付ける |
| `snapshot.go` 警告の収集、`collection.go` | コレクションは collectionView を使う。WarningMessages 全体をベルにコピーしない。SI-5 の suppressSceneWarnings と独立に、条件ごとの known を計算する |
| 新規案 `internal/core/notices.go` / `notices_store.go` | 状態遷移・投影・既読 / ファイル形式・検証・persister。app 共通の保存容器と世代識別を使い、上限付きの最終保存を行う |
| `internal/app/app.go` createGeneration/stopGenerationLog/runApp | app が保存容器を1つ所有し、Deps.NoticesPath（BaseDir/state/notices.json）と Deps.NoticesStore で全世代へ渡す。cancel→上限付き最終保存→wg.Wait→新世代 createGeneration。旧I/Oが残っても新世代へ進む |
| `internal/app/app.go` pageBackend | 埋め込み web.Backend の静的 interface にない SeenNotices を明示的に転送する。SettingsTransaction は触らない（SI-7 の責務） |
| `internal/web/web.go` route/apiHandler、同 `notices.go` 新規案 | route に POST を登録して認証経路にも認識させ、専用 handler を追加。status と SSE は共通の Snapshot.Render を使う |
| `internal/app/gui.go` WindowState | 生 Snapshot を渡す契約を維持。窓は Notices.Unread を読むだけで既読を進めない。文の翻訳と件数の描画は SI-11 |

## 1. ファイルと寿命

ファイルは config.yaml の隣の `state/notices.json`。次は概形（message の値は翻訳前）。

```json
{
  "version": 1,
  "latest": 42,
  "seen": 40,
  "events": [
    {"id":42,"kind":"event","type":"error","at":"2026-12-10T00:00:00Z",
     "message":{"code":"example.error","values":{}},"page":""}
  ],
  "conditions": [
    {"key":{"type":"collection_unset","values":{}},"id":39,"kind":"condition",
     "at":"2026-12-09T00:00:00Z",
     "message":{"code":"obs.collection_unset","values":{}},"page":"settings"}
  ]
}
```

- `type` は error/renamed/rebuilt 等の内部識別子。公開 items に key/type を出さない。条件には常に kind=condition。
- Msg 値の codec 案: 各値に `type`（string/number/bool/null/msg/msgs）と `value` を持たせる。入れ子を復元して `i18n.Render` に渡す。`map[string]any` への単純 Unmarshal だけでは CameraMsg が壊れる。
- `visible`・known・unread は保存しない。再起動後、実際の設定・接続と照合して決める。seen も同じファイルで全ブラウザ共通。
- New は保存容器に未保存の最新全量があればファイルより優先して復元し、なければ毎回ファイルを同期で読む。検証→状態復元→初期設定の照合→最初の publish の順。NoticesPath が空ならメモリだけで動き、store/persister/保存 goroutine は作らない。New 自体は worker を開始せず、Run 未開始の世代は書かない。
- 検証: 版1、0≤seen≤latest、全idは正かつlatest以下で重複なし、条件キー重複なし、events≤20、kind/時刻/Msg の構造が妥当。未知の type の項目だけは読み捨て、latest/seen は保つ（版1内の種類追加・旧ビルドへの復帰に対応）。その他の構造破損は全体を D10 にする。
- 消失（ENOENT）は警告なしの空（latest=seen=0）。壊れ・未知版・読取失敗は D10。初期照合で実在する条件は新番号を得る。古いブラウザの大きな upto は現在の latest で頭打ちにする。
- 稼働中に削除されてもメモリは初期化しない。次の保存または最終保存で復元する。dirty がなくても次の保存機会にファイル欠落を確認して再作成する。削除後、メモリの引継ぎもないプロセス起動では空から。
- 内容変更ごとにメモリ内 revision を進め、全体の不変な写しを persister に渡す。items の可視性だけの変化では保存不要。
- 同じフォルダの一時ファイルへ全量書込→Sync→Close→Rename。途中失敗は旧ファイルを保ち一時ファイルを除去。書込失敗の注意は status/ログに出し、成功時に消す。
- 「再起動して反映」は受付終了→loop終了→最後に公開済みの revision の最終保存（合計2秒まで）→Run復帰→app の wg.Wait→新 New。loopを抜けた後は再publish・最終照合しない。追加はloopだけなので、停止中の外部状態を読み直して通知を増やす必要はない。
- 保存容器は最新全量（未保存分を含む）、最後に受け付けた世代番号、revision、commit用mutexを持つ。Run開始時に世代を登録し、最新全量を同期的に引き渡してからI/Oを依頼する。Newだけで失敗した世代は保存・世代登録をしない。
- 一時ファイルの書込・Sync・Close はcommit用mutexの外。Rename直前にmutex内で世代/revisionを再確認し、古い要求なら破棄、現在の要求だけRenameする。世代登録は別の短い状態mutexで行い、commit用mutex取得後にその状態mutexで世代/revisionを再検査する。新世代の受付後にcommitを始める旧要求は捨てる。受付より前にcommitを開始済みのI/Oは取り消せないため、次項の直列化で扱う。古い完了で最新全量・dirtyを消さない。世代ごとに一意の一時ファイルを使う。
- 最終保存の期限でRunはI/O完了を待たず戻れる。OSのI/Oが戻るまでgoroutineが残る場合がある。commit区間が固まっても新世代の起動を待たせないため、世代の受付・メモリ引継ぎは別の短いmutexで行う。commit中の旧Renameが遅れて完了する場合は新世代のcommitを必ずその後に直列化し、旧内容が新世代の保存を巻き戻す順序を許さない。

## 2. 種類・条件と「分かるとき」

`known=false` は削除ではなく保留。`known=true && absent` のときだけ記録を捨てる。同じキーが戻れば元の id/at、確定して消した後なら新 id/at。

| 条件種別 | キーの値 | known / 条件の存否 | 並べる条件 |
|---|---|---|---|
| collection_unset | なし | legacy中は未知、それ以外は known。setting==空なら存在、値を入れた時点で不在 | 存在し、legacy でない |
| collection_mismatch | current, setting | 接続中・非legacy・現在名が既知なら known。setting が非空で current≠setting のキーだけ存在 | known かつ存在 |
| scene_missing | name | match で接続中、かつ core の §5.3 の評価が完了したとき known | known かつ下記の missing 式で選んだ名前 |
| scene_unresolvable | name と解決不能の理由値 | 同上。NoteTaken/NoteConflict 等から作る | 同上、引けない名前 |
| scene_rename_blocked | name と変更先・理由値 | 同上。NoteRenameBlocked 等から作る | 同上、直せなかった名前 |
| scene_write_failed | なし | New後の最初の§5.3評価までは未知。以後はSI-17の失敗／延期・前提変更の合計5回で存在、成功・候補消失・対象変更で不在 | knownかつ存在なら接続・門に依存せず並べる。名前単位の集約外の1件 |

- 不一致の既知評価で旧キーが消え別の current/setting が現れたら、新番号。offline/legacy/名前不明中は過去の不一致を保留する。
- シーン注意は match 以外（offline/unset/mismatch/legacy、切替途中）で保留。対象を戻して同じ問題なら元の番号。新対象で match になり評価した時点で不在の旧キーを消す。
- §5.3 の Result.Skipped（空の地図で未評価）も known=false とする。成功した評価の空の注意集合は known=true の不在と区別する。
- 名前ごとの候補を D06 で1件に絞ってから照合する。scene_write_failed は名前を持たず、同じ名前のほかの注意を隠さない。Newでは保存済み番号を保つが最初の§5.3評価まで並べず、その評価とSI-17の状態から存否を確定する。
- シーン条件の入口はloop内の `setSceneNotes(evaluated bool, notes []sceneNote)` に統一する。sceneNote は名前・種類・値を持つ。Skipped・非matchは evaluated=false、評価済み空集合はtrue。できごとは `addEvent(...)`、書込失敗の状態は `setWriteFailed(bool)` で渡す（初回評価前は未知）。SI-10試験はこの境界を直接呼ぶ。SI-16までは製品入力は evaluated=false のままで6bの実機ではシーン注意はベルに出ない。コレクション通知を確かめるSI-12には影響しない。SI-16は評価結果の境界を残し、SI-17でベルへの接続を完成させる（BW-D10）。
- BW-D08 と対象・出所を次の同じ文にそろえる: 「欠落注意は従来の対象（待機、有効な開始時のシーン）を core で引く。待機先の欠落は既存 fallback 警告を使う。無効の開始時のシーンは追従対象だが欠落注意の対象にはしない」。参照表は変更しない。
- ベル用 missing は、評価済みmatchの非空地図で `N = distinct(非空の待機名 ∪ 有効な開始時の非空名)`、`missing = N − keys(Bindings) − keys(Unresolvable)`。Unresolvable の名前は欠落と重複させず引けない注意にする。行の待機先の欠落は既存fallback警告を入口のadapterで名前単位へ変換し、同じsetSceneNotesにまとめる。行番号・役割はキーに含めない。WarningMessages全体をコピーしない。
- statusのobs.scene_missingはBW-S03どおりUnresolvableも欠落扱いにするが、ベルでは上記の強い注意にする。一致時のOBS由来missingの除外はSI-16。statusとベルは同じ評価結果を使い、表示上の集約だけを分ける。
- Studio Mode、slow reader、hidden の件数、ソース注意、カメラの DOWN/回復、シーン切替はベルの対象外。`obs.standby_unset` も名前を選んだ注意ではなく対象外。
- できごとは本体の新規エラー、改名成功（項目ごと）、作り直しへの再結合。改名・再結合を見つける処理は SI-16/17 が供給し、publish のたびに再生成しない。
- 新規できごと・新規条件・まとめ直したエラーは `++latest` を割り当てる。同一条件・既読・非表示・削除では進めない。
- エラーをまとめると直前のエラー行を置換し、id/at のみ今回へ進める（文とpageは同じ）。既読でも再発は新しい番号になる。直前の判定は保存された最新のできごとから復元できる。
- `offerError` では新規発生をまず履歴に記録し、既存の時刻比較で last_error を選ぶ。時刻が古く選ばれない発生も履歴には残す。上書きされない last_error がまとめられた行を指していたら、その notice_id も新idに更新する。
- `last_error` 自体と発生検出の前回値は永続化しない（現行どおり）。起動時に supervisor が改めて報告したエラーは新規発生。履歴から last_error を復活させない。

## 3. status と既読 API

生 Snapshot に `Notices{Latest, Seen uint64; Unread int; Items []Notice}`、LastError に `NoticeID uint64`（JSON `notice_id`）を足す。
Notice は `ID, Kind, At, Message i18n.Msg, Page`。公開の例:

```json
{"notices":{"latest":42,"seen":40,"unread":1,"items":[
  {"id":42,"kind":"event","at":"2026-12-10T00:00:00Z","message":"…","page":""}
]},"last_error":{"notice_id":42,"at":"2026-12-10T00:00:00Z","source":"switcher","message":"…"}}
```

- latest は保留・追出済みも含む発行最高水位。空の items は `[]`。`unread = count(items where id > seen)`。latest−seen ではない。
- LastError はベルで既読になっても core から消さない。イベントが20件から追い出されても notice_id は有効な発行済み番号のまま。
- Render は notices の各文も言語化し、元 Snapshot と Msg.Values を変更しない。SSE の status も同じ契約。窓は raw Msg を必要に応じて自分の言語で直す（SI-11）。
- `Core.SeenNotices(ctx context.Context, upto uint64) error` 案。専用要求を loop に送り、`seen=max(seen,min(upto,latest))` を適用→publish→応答。ファイル保存の完了は待たず、上限付き最終保存とメモリ引継ぎの対象にする。
- web は小さな optional interface で呼び、pageBackend が転送する。新 route は認証 cookie と既存の変更 API 用 `X-IRL-Live-Keeper: 1` の検査を通す。GET は405、未認証・ヘッダなしは既存管理APIの断り方。
- POST `/api/notices/seen`、本文 `{"upto":42}`。D09 の400と成功200。未対応 backend・停止中・ctx終了は503（既存 api.stopped/deadline/canceled の文）。受理後のctx終了は既読が適用済みの可能性があり、再送は安全。
- SI-7 の通す一覧どおり、legacy/unset/offline/match/mismatch 全状態で通す。collection.locked を返さず、OBS を呼ばない。
- API は upto が実際に表示された番号かは検査しない。頭打ちは loop で処理した時点の latest。古いブラウザ・多タブの順序逆転でも seen は戻らない。
- SI-11 は開いた時点の seen を●用に固定し、表示済み最大idを開閉時に送る。閉じるまでに表示していない新着を既読にしない。操作欄の localStorage の閉じ印・streamEndDismissal は seen に送らない。

## 4. 入口 × 状態と試験の表

略記: K=known な条件を照合、U=条件を保留し非表示、E=できごと。各 NT 行を同名の Go テーブル試験の subtest にする。

| 行名 / 入口 | 状態・前提 | 結果・不変条件 / Go で確かめること |
|---|---|---|
| NT-01 New | 有効ファイル | latest/seen/履歴を復元。シーン・不一致は初期U、未指定は非legacyでK、復元書込失敗は初回評価までU。初回publishで番号を無用に増やさない |
| NT-02 New | 消失／壊れ／未知版／退避失敗 | 消失は空、他は警告と空。新条件は1から。保存・再読できる。古いuptoを頭打ち。既存ファイルへの途中書込失敗で旧内容を失わない |
| NT-03 publish / Tick | 同じ入力を何度も読む | Eなし、同一条件は同じid/at。warningMessages の出入り・条件の非表示だけではlatest不変 |
| NT-04 エラー発生 | Code/Values 同一が連続、値のmap順違い | Eを置換、件数一定、id/atが進む。既読後の再発はunreadが1増える。Source違いでも同一性は文で決まる。時刻だけ違うMediaMTXのERR行も1件、本文差は別件 |
| NT-05 エラー・別E | A→B→A、途中に改名E | 別件。条件更新だけのA→AはNT-04。同時刻は検出順に採番。古い時刻の発生も履歴に残りlast_errorの選択は現行どおり |
| NT-06 21件目 | 条件も複数ある | Eは20件で最小idを追出し、条件は残す。追出し・全条件解消でもlatest/seenを下げない |
| NT-07 OBSConnected/地図 | match、§5.3評価済み | シーンK。直接setSceneNotesを呼び、Bindings/Unresolvable/missing式、空待機・無効開始の除外、fallbackの名前集約を検査。同じ名前が待機・開始・複数行にあっても1件、強い注意を優先。未評価Skippedで消さない |
| NT-08 OBSDisconnected→Connected | OBS起動し直し、同じ問題 | 不一致・シーンU→Kで元id。U中はitems/unreadから除外、Eは残す。切替途中も同じ |
| NT-09 地図/対象の変更 | match→mismatch→元のmatch | シーンはU→元id、コレクションはKで新規・解消。同じ名前でも注意種別/値の変更は新id、確定解消→再発も新id |
| NT-10 ApplySettings | 未接続で未指定→対象あり | 未指定は即削除。不一致・シーンはU、接続を待たずitems/unread減少。対象を再度空にすると新id |
| NT-11 接続・地図 | legacy（対象空も）／現在名空の接続 | D12。旧不一致を消さずU。legacyだけの警告、collection_unknownはstatusだけ。通常接続で元条件なら元id |
| NT-12 SI-17結果 | 書込失敗、延期＋前提変更5回、成功・候補消失 | 複数候補・変更先変更でも値なし書込失敗1件、同名の別注意を隠さない。初回評価までU→以後K、30秒再試行で増えない、offlineでも表示。成功・選び直し・対象変更で消す。成功Eは項目ごとで別番号 |
| NT-13 SeenNotices | upto=0/seen未満/同値/latest超過、要求逆転 | max/minの式。latest・項目idは不変。保留中の古い条件もカーソル以下なら再表示時にunreadなし |
| NT-14 API開閉相当 | seen=3で4を表示→POST4→5を表示→POST5 | 開時・閉時の送り直しでseen=5、同じPOSTの再送安全。●用の旧seen=3を返却Snapshotが壊さない（●描画自体はSI-11） |
| NT-15 API | 5状態×正しいPOST、不正本文/認証/メソッド/停止 | 全状態200。D09の各400、405、認証・ヘッダの断り、503、pageBackend転送。seen更新後のSnapshot/SSEを読める。itemsが空のstatus/SSEはnullでなく[] |
| NT-16 Run終了→New | 通常終了／再起動して反映、保存直前にE・既読 | 最終rev保存成功または上限後に新New。保存失敗でもメモリから番号・seen・保留条件idが続く。旧I/Oを遅延させ、新世代登録後の旧commitを捨て、新世代保存後も巻き戻さない |
| NT-17 persister | 書込中に更新、失敗→回復、ctx終了 | 通常1秒に1回以下、最新revへ収束。最終失敗が続いても合計2秒の上限でRunが戻りErrorログ1行。I/Oが固まる場合も上限で戻り、goroutineはI/O復帰まで残りうる。復帰した旧処理は新世代を上書きしない |
| NT-18 Render/購読 | JA/EN、入れ子CameraMsg・Msg配列、保存再読 | 文を両言語で直せる。言語でid/seen/unreadは変わらず、共有Snapshotを変えない。窓向け生SnapshotのUnreadがHTTPと一致 |
| NT-19 last_error契約 | 操作欄を閉じる／ベルの既読POST | ローカル閉じだけではAPIが呼ばれずunread不変。POST後もlast_errorを残しnotice_id≤seen。操作欄の実際の非表示はSI-11のNode試験 |

| NT-20 本体起動し直し→OBS接続 | 条件と既読を保存→新New→同じ条件を評価 | 初回Uから元id/atで再表示し未読が増えない。書込失敗も初回評価まで非表示 |
| NT-21 ファイル消失／未開始世代 | 稼働中削除、createGeneration途中失敗 | 次の保存で全量復元。Run未開始ならworker・書込・世代登録なし |
| NT-22 読込互換／メモリのみ | 版1の未知type、NoticesPath空 | 未知項目だけ捨てlatest/seen維持。他の構造破損はD10。空pathはメモリで動き保存goroutineなし |

§9「お知らせ」の Go 分は NT-01〜22 で網羅する。言語の画面切替、小さな窓の件数描画、●の保持・操作欄のDOMは SI-11 で検証し、NT-14/18/19 はその入力契約を検証する。
実装時の検証候補: `go test ./internal/core ./internal/app ./internal/web` と同範囲の `go test -race`。この設計作成では製品試験は実行・追加しない。

## 5. 並行処理と保存の不変条件

| 所有者 / goroutine | 扱うこと | ロック・停止の規則 |
|---|---|---|
| New の呼出元 | ファイル読取、初期条件照合、初回publish | Run開始前だけ状態を直接触る。初回のdirtyもRunへ引き継ぐ |
| core.loop | noticeState/latest/seen、エラー追加、条件照合、SI-17結果の受取 | 唯一の更新者。executor/obs/supervisor/app/HTTPから直接appendしない。HTTPはseen要求、改名結果は既存の設定列へ送る |
| publish（loop/New） | エラー検出→条件照合→投影→deep copy→atomic公開、dirtyなら保存要求 | Msg.Values/入れ子/列を共有して後から変更しない。Snapshot読者はファイルやnoticeStateを触らない |
| notices persister（Run所有） | 世代内の最新revを1本で書く。失敗を記録し再試行 | pending最新写しの交換だけ短いmutex、容量1のwakeで起こす。I/O中はpending mutexを取らない。同時writerを作らない |
| HTTP / WindowState / SSE | 公開Snapshotの読取、HTTPだけseen要求 | App.muを持ってcoreの応答や保存を待たない。core側からApp.muを取らない。WindowStateはatomic Snapshotだけ読む |
| loop終了後のRun | 最後の公開済みrevisionをsubmitし、合計2秒までflush | 再publishしない。受付終了後は新規要求を拒否。上限ならErrorログで戻り、workerの無期限joinはしない |
| app 世代停止・共通保存容器 | HTTP停止→cancel→上限付きRun復帰→wg.Wait→次世代New | 未保存全量を引継ぎ、世代/revisionを検査してcommitを直列化する。親ctx取消しでも2秒の保存機会を与える |

- 受付終了は Stopping 開始またはctx取消しをloopが認識した時点（早い方）に一度だけ確定し、投入と同じmutexで直列化する。SeenNoticesだけでなくApplySettings/Command/SelectScene/Stoppingなど停止を待つ全入口で受付終了信号を使い、新規・未処理要求へErrStoppedを返す。処理中の1件だけ完了可能。
- stoppedはloop終了・未処理要求の解放後、最終保存の前に閉じる。Run復帰は上限付き最終保存の後。これにより全入口がディスク待ちに巻き込まれない。
- 通常publishはディスク待ちをしない。書込完了はrevision/失敗状態だけを渡し、workerはnoticeStateを変更しない。最終flushは最終revisionの完了だけを成功と認め、古い完了と混同しない。保存失敗をベルへ再帰追加しない。
- `0≤seen≤latest`、保持idは一意、発行順は単調。unreadは常に公開itemsだけから算出。条件の未知は記録削除・新規採番の理由にならない。
- ブラウザ別の閉じ印はサーバーへ保存しない。サーバーのseenを動かす入口は明示的な既読POSTだけ。状態表示・窓を開く・再接続・言語変更では進めない。

## 履歴

- v0.2（2026-12-10）: Fable C-1、I-1〜I-3、M-1〜M-4を反映し、Q1・Q2を決定。保存上限・世代引継ぎ・入力境界・互換読込・試験行を補足。

## spec に足す文

指揮者が追記する案。この作業ではspecは変更しない。

### §6.2（条件と分かるとき）

> 不一致が分かるのは、古いOBSでなくつながっていて、今のコレクションの名前が読めている間とする。古いOBSにつながっている間は未指定も分からないものとし、番号を保って並べない。現在名が読めない接続のobs.collection_unknownはstatusだけに出し、ベルには加えない。
>
> 「シーンの名前の変更を設定ファイルに書けませんでした」は値のない1件とし、名前ごとの集約の外に置く。同じ名前のほかの注意を隠さない。起動し直した後は最初の§5.3の評価まで分からないものとし、番号を保って並べない。

### §6.2（保存と終了）、§5.2（書き切る意味）

> 止めるときの最後の書き込みは、進行中の書き込みの待ちを含め合計2秒まで再試行する、上限付きの最善の努力とする。書けなければErrorログ1行を出して終わる。その分のお知らせと既読は、プロセスを次に起動したとき失われることがある。強制終了・電源断では直前1秒分が失われうる。
>
> 「再起動して反映」ではappが共通の保存容器を持ち、書けなかった最新全量もメモリで次のcoreへ渡すので、番号と既読は戻らない。未保存の中身がなければNewは毎回ファイルを読む。古いcoreの遅れた書き込みを世代とrevisionで検査し、新世代の保存を巻き戻さない。
>
> 受付終了はStopping開始またはloopの取消し認識時とし、全要求入口に適用する。loop終了と未処理要求の解放後にstoppedを閉じ、最後の公開済みrevisionだけを保存する。Runは保存成功または上限で戻り、I/Oが戻るまでgoroutineが残ることがある。
