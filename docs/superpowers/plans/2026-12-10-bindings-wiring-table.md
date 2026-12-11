# SI-16 — core と app の結び付き・core へ渡す列の設計表

- 版: v0.5（2026-12-11）。実装前の案。今回の変更は本表と task 表の SI-16・SI-17・変更履歴だけ。製品コード・試験・spec は変更せず、commit しない。
- 正: [spec v1.04](../specs/2026-12-09-scene-identity-design.md) §5.1〜5.5・§8・§9、[task 表](2026-12-10-scene-identity-tasks.md) SI-16 / SI-17。
- 引継ぎ: [SI-15 v0.2](2026-12-10-switcher-table-bindings.md)、[SI-5 v0.2](2026-12-10-core-table-collection.md)、[SI-6 v0.2](2026-12-10-outer-gate-table.md)。現行実装の SI-14・SI-15 の型を使う。
- 目的: 名前をまだ書き替えていない間も同じ UUID を使い、設定ファイルを書いた順を core まで保つ。以下の型・名前・未規定の動作は実装役へ渡す提案。

## 0. 決めた細部

| 行名 | 決めた細部（案） |
|---|---|
| BW-D01 | 列は core ごとに mutex + 上限なし FIFO + 容量1通知。固定容量チャネルや満杯時の破棄・上書きは採らない。投入は受信・I/O・応答を待たない（短い mutex の競合はある） |
| BW-D02 | 通常保存の投入と応答待ちは別 API。通常保存には容量1の返信、改名結果には返信なし。loop は1件ずつ FIFO から取り出し、残りがあれば再通知する |
| BW-D03 | `StartSceneName string` を Deps / SceneSettings に追加。無効でも名前を保持し、既存 `StartScene *string` は実行の有効・無効に使う。設定の版は app の `uint64`、core へ渡さない |
| BW-D04 | core の新しい記録 I/O 配線は SI-16。起動時の Parse/Startup、通常の記録更新・作り直し・対象破棄・停止時 flush を含む。控え保存の完了待ちと改名要求・結果処理は SI-17 |
| BW-D05 | 一致の空地図は Resolve の Skipped を尊重し、候補を変えない。ただし設定入力の手順0・1は先に行う。添付表は整備後の設定と記録から投影する。実解決は地図に存在する UUID だけ。空地図から大量の新しい欠落注意を作らない |
| BW-D06 | 切断時は最後の添付表を保持。設定入力のたび、状態に依らず地図なしで手順0・1（不要行・値違いの記録の破棄）を行い、変更を保存する。切断中はその後の記録から全量投影（§8 Q1） |
| BW-D07 | 投影で同じ名前に異なる UUID があればその名前を Unresolvable にする。記録なし・値違いだけでは Unresolvable にしない。unset/mismatch/legacy では明示的な空表を渡し、別対象の結び付きを使わせない |
| BW-D08 | status は一致中だけ結び付きで種類と親を算出。欠落注意は従来の対象（待機、有効な開始時のシーン）を core で引く。待機先の欠落は既存 fallback 警告を使う。無効の開始時のシーンは追従対象だが欠落注意の対象にはしない |
| BW-D09 | UpdateScenes は入口と問い合わせ後の公開時の両方で設定の版と接続を確認。同じ版は再適用しない。接続時 checkNames だけは接続識別を検査し、取れた一覧と公開時の今の名前から注意を作る。完了時に地図を書き戻さない |
| BW-D10 | 記録更新・最新 Result.Notes の保持・status の専用 code は SI-16。NoteTaken / NoteConflict → scene_unresolvable（status は scene.unresolvable）、NoteRenameBlocked → scene_rename_blocked（status は scene.rename_blocked）、NoteRebuilt → addEvent の再結合できごと。条件は setSceneNotes(evaluated bool, notes []sceneNote)、書込失敗は setWriteFailed(bool) に渡す。ベルへの接続と改名成功できごとは SI-17（SI-10 に依存）。詳細・文・評価条件は §5 の共通入口 |

上限なし列は全件保持を優先する。受理後に context が切れても要求は取り消さない。停止境界は §3 に固定する。

## 1. 実装を置く所と型の契約

| 場所（実装時） | 責務 |
|---|---|
| `internal/core/settings.go` / `core.go` | settingsCh を FIFO の通知へ変更、投入・待ち API、loop の種類別受信、全量設定保持 |
| 新規 `internal/core/sceneids.go` / `sceneids_store.go` | 記録の所有・引き直し・投影・変換、起動ロードと非同期永続化。`hidden.go` の persister の形に従うが保存先は別 |
| `internal/core/collection.go` / `snapshot.go` | 門と同じイベントへ添付、status の結び付き解決、OBS 由来の欠落注意だけを差し替え |
| `internal/app/wiring.go` / `app.go` / `settings.go` | 対象と記録パスの起動配線、StartSceneName、保存版、全 Scenes、応答後の反映完了 |
| `internal/obs/ws.go` / `refresh.go` / `wssession.go` | UpdateScenes の版、接続時照合を含む古い警告の公開防止。app の OBS interface と偽物も追随 |

```go
// 追加案。既存フィールドは保つ。
// core.Deps: StartSceneName string; SceneIDsTarget sceneids.Target
//            SceneIDsPath string; SceneIDsRestored sceneids.File
// core.SceneSettings: StartSceneName string
// StartScene != nil のとき *StartScene == StartSceneName を app が保証する。
// core.Settings.Scenes にも cloneScenes を通じて保持する。

type settingsInput struct { // core 内部。どちらか一方だけ非nil
    Change *SettingsChange
    Rename *RenameResult // SI-17 で消費。SI-16 では受信枠の契約を固定
    Reply chan error     // 通常保存のみ、容量1
}
type RenameOutcome uint8 // Written / Failed / Later / PreconditionsChanged
type RenameResult struct {
    ID int
    Outcome RenameOutcome
    Names settings.SceneNames // Written のときの全量。無効の Start も含む
}
// EnqueueSettings(change SettingsChange) (<-chan error, error)
// EnqueueRenameResult(result RenameResult) error // SI-17、待たない
// ApplySettings(ctx context.Context, change SettingsChange) error
// obs.WS.UpdateScenes(version uint64, names []string)
```

`SceneIDsTarget` は host/port/collection の完全な組。`coreDeps` が config から構成し、Password は含めない。
`SceneIDsPath` は `state/scene-ids.json`。空パスは試験用のメモリのみ。ロードは core 作成の直前に core のロード関数を app が呼び、New に復元値を渡す（hidden と同じ分離）。
`SettingsChange.Scenes` の nil=変更なしは内部・既存呼出しの互換に残すが、app の通常保存では必ず非nil。
既存の有効 StartScene だけを指定する呼出しとの互換のため、core は非nilならその値を要約の Start に使い、nil のときだけ StartSceneName を使う。app は両者を同じ名前で渡す。
`settings.SceneNamesOf` と同じ順の要約を core の現在値から作る。StartEnabled は `StartScene != nil`。
`ApplySceneNames` と `NewWriting` / `ApplyWriting` を使う実際の改名処理は SI-17。SI-16 で先行実装しない。

## 2. core の引き直しと添付

loop が所有する値は `sceneids.File`、現在の `SceneNames`、最新の `sceneids.Result`、全量の `switcher.SceneBindings`、記録 revision。
`sceneids.Resolve(sceneids.Input{Map: c.mapCopy, Names: names, StartEnabled: enabled, Entries: file.Entries, Writing: file.Writing != nil})` を使う。
Result.Bindings は複製し、Unresolvable の true のキーだけを `map[string]struct{}` に変換する。switcher は sceneids を import しない。
**Resolve の実行条件は collectionView が match、かつ停止開始前だけ**。停止開始後は Resolve せず最後の表をそのまま添え、記録を変えない。SI-6 の `outerAllowed` は legacy も通すので流用しない。

| 行名 / 入口 | 取り込む順・引く入力 | 添付・その後 |
|---|---|---|
| BW-E01 New | 復元ファイル→Startup(file, target, 初期要約)→現在記録から投影 | 初期 ScenesConfigured に非nil全量と GateNone。設定公開も無効 Start の名前を含む |
| BW-E02 OBSConnected | 旧外状態を控える→prepareMap（接続・legacy・mapCopy）→新 collectionView→match なら Resolve | 元の OBSConnected に門と全量表→Machine→noteGate→outerTransition→公開・通知。ScenesConfigured を重ねない |
| BW-E03 SceneMapChanged | prepareMap の拒否を先に適用。通れば写しと Enabled の重ね合わせ後に Resolve。地図同値でも毎回呼ぶ | 元の SceneMapChanged に門と表→同じ順で公開。sameMap 早戻りに先立つ。新規シーン名/UUIDだけでも検出 |
| BW-E04 通常設定 | 旧外状態確保→新 Scenes/カメラ/URL/対象を取り込む→対象変更の破棄→地図なしの手順0・1→現在地図で Resolve または投影 | Scenes/カメラ入力あり、門変化、表変化のいずれかなら ScenesConfigured を1回。Machine→外の遷移→Settings/Snapshot/制御情報→通知→返信 |
| BW-E05 OBSDisconnected | prepareMap で地図無効→元の切断イベントのみ | 記録と最後の表は維持。門は none。新表を持たせるための設定イベントは送らない |
| BW-E06 切断中の設定 | 新設定→対象変更なら記録破棄→地図なしの手順0・1→記録投影（§2下） | ScenesConfigured に全量と GateNone。設定比較は旧表と新表、実解決は再接続まで行わない |
| BW-E07 対象変更 | 新しい target へ替え、entries/writing/結果・表を破棄、保存 revision を進める | 新状態が match なら空記録から Resolve。それ以外は空表。接続先変更は ApplyRestart の新 core で Startup |
| BW-E08 記録変更 | 地図なしの手順0・1、Resolve の非Skippedの Entries、Startup の整備、対象破棄、SI-17 の成功移動を取り込む | revision が変われば保存依頼。SI-17 の移動後は現設定・現地図で再Resolveし全量を設定イベントに添付 |
| BW-E09 項目/カメラ/Tick | 設定名・シーン UUID/名前の記録を変えない | Resolve は呼ばない。status は最後の表と現在の写しを使う |

投影: 現在の非空項目を列挙し、standby/start は item、行の両端は (item, row=現在の scene 名) で記録を引く。
記録名==現在値、UUID非空のものだけ結ぶ。無効 Start も列挙する。欠落・値違いは未登録。異なるUUIDの同名衝突は BW-D07。
投影は記録を書き替えず、候補も作らない。切断中の unset でも同じ対象の記録投影を使うが、対象を空へ替えたなら先に破棄済み。
設定入力（通常保存・SI-17 の Written）ごとに、切断・unset・mismatch・legacy・空地図を含む全状態で、sceneids に追加する地図なしの整える関数を使い手順0・1を行う。Resolve と同じ実装を共有し、削除は revision を進め保存する。Written は控えどおり記録を移してから新しい名前で整える。停止開始後は記録を変えない。
接続中 unset/mismatch/legacy は Resolve を行わず、整備後の記録は保つ（対象変更時は破棄）、添付表は空。元の一致へ戻れば再Resolve。
一致の空地図では記録投影した表を添えるが Result の空の辞書を「全部消す指示」と誤読しない。新規記録・作り直し・改名要求は作らない。
設定の名前を Result.After に先行変更しない。SI-16 の終点では RequestWrite は次 task の入力候補として保持するだけ。

### 記録ファイルの寿命

| 行名 | 誰が・いつ・何をするか |
|---|---|
| BW-P01 起動 | app の世代作成経路から core ローダーを呼び ReadFile→Parse。欠落は空、破損/版違いは空とログ1行。New が初期要約で Startup。対象違い/after/before/どちらでもないの純粋な処理は既存 SI-14 を使う |
| BW-P02 通常更新 | core loop が非Skippedの結果をメモリへ反映し Marshal 用の独立した写しと単調 revision を persister へ渡す。初記録、不要行・値違いの削除、作り直しを SI-16 で保存する |
| BW-P03 非同期書込 | core 寿命内の専用 worker が一時ファイル→rename。通常更新は最新の未着手全量へまとめてよい。単一 worker で古い revision を新しいファイルの後へ書かない。失敗はログと再試行（既定5秒）、メモリの結び付きは巻き戻さない |
| BW-P04 停止 | beginStop で受理を閉じ、最後の revision を確定して保存を開始。finishStop と Run の終わりの両方（ctx.Done、Stopping の待ち切れも含む、waitSyncWrites と同じ位置）で同じ保存を上限つきで待つ。親 ctx の取消しとは独立に、進行中 I/O の待ちを含む合計2秒を共有し、間隔制限なしで数回再試行。成功または上限で戻り、上限/失敗は Error ログ1行。無期限の worker join はしない。beginStop を通らない Run 終了でも受理を閉じ最終 revision の保存を開始する。通常 loop は I/O を待たない |
| BW-P05 SI-17 への渡し | 書けた revision の完了通知は SI-16 で作る。SI-17 は控えの永続化にその通知を使い、成功を受けた loop だけが app へ頼む。通常更新とのまとめで控えを未保存のまま飛ばさない障壁は SI-17。停止時も未決控えを消さず flush |

停止保存は [SI-10 v0.2](2026-12-10-notices-table.md) NT-D11・保存契約と同じ上限つきの最善の努力とする。未保存の最新全量は app 共通の保存容器で次世代へ渡す。世代/revision を rename 直前に再検査し commit を直列化、旧完了で最新 dirty を消さない。期限後に I/O が残る場合も新世代の core の loop・受付・停止は待たせず、古い保存が新しいファイルを巻き戻さない。ただし旧世代の I/O が commit の直列化の中（rename など）で止まったままのときは、新世代の保存の完了はその I/O が戻るまで待つ（ディスクが固まった間は保存できないのと同じとみなし、保証の外とする。SI-16 のレビュー I-2 の決め）。控えから戻したときは、記録の入れ物の未保存の全量を捨て、旧世代の保存の権限を無効にし、現世代の保存が成功するまでディスクの旧記録を採用しない（同じプロセスの中）。ただし、旧世代の rename が止まったまま復元のあとに終わり、現世代の保存も失敗し続けたまま本体を終えて起動し直した場合は、戻った旧記録を読みうる。重なった故障の場合として保証の外とする（SI-16 のレビュー3回目の決め）。プロセスを終えた場合は未保存分を失いうる。

Startup は一致の確認前にもクラッシュ復旧のため行う。通常 OBS の追従・新規 UUID 記録は一致になるまで始めない。
作り直しは設定を書かず、新 UUID をメモリ・記録・添付表に反映する。NoteRebuilt は同じ記録で再Resolveすれば繰り返さない。ベルへの通知配線は BW-D10。

## 3. app → core の一本の列

`settingsCh` は容量1の起床用 `chan struct{}` に替え、データは `settingsMu` が守る `[]settingsInput` と先頭位置で持つ。
投入で深い写し（ポインタ・slice・SceneNames の行を含む）を作り、mutex 内で末尾へ追加→非停止通知→mutex 解放。
loop は通知で先頭1件を外し、残りがあれば通知を戻す。空の古い通知は無視。処理と publish は mutex の外。まとめて全件処理して他入力を飢えさせない。
**順序の確定点は末尾への追加**。通知の順・select の選択順ではない。保存をまとめて捨てたり、新しい通常保存を改名結果より優先したりしない。

| 行名 / 送り手 | 投入・順序・待ち方 |
|---|---|
| BW-Q01 通常保存 | SettingsTransaction が App.mu 下で Write 成功→版を進め保存単位に保持→ApplySaved で ApplyApplying。applyLive は全 Scenes（StartSceneName含む）と対象を作り投入する。既存カメラ差分省略は可 |
| BW-Q02 通常応答 | applyLive は App.mu を持たず ApplySettings で待つ。ApplySettings は停止の事前確認→EnqueueSettings→返信/ctx/stopped を待つ薄いラッパー。ctx は投入のあとの応答待ちにだけ使い、ctx が終わっていても停止していなければ投入する（SI-17 のレビューの決め。SaveSeq が追いつかない道をなくす）。成功返信は設定・Snapshot・制御情報公開後、OBS バッチ完了は待たない |
| BW-Q03 待つ間の別保存 | 製品経路では Applying により次の通常保存は既存409、改名は SI-17 の Later。低レベルAPIに別要求が来ても末尾追加は直ちに完了、FIFOで全件処理し各自に返信する |
| BW-Q04 反映完了 | 応答成功後、版付き UpdateScenes と既存の URL 処理を App.mu 外で行い、finishApplyLive の一つの App.mu 区間で liveConfig/g.target の差替えと ApplyApplied を行う。古い cfg を完了後に再代入する処理を置かない |
| BW-Q05 失敗/期限切れ | 受理前の停止だけは投入しない（ctx の取消しは投入を止めない）。受理後の待ち切れは列から消さず、停止で未処理を解放する場合を除き core は必ずあとで反映し、容量1返信へ送る。app は ApplyFailed のまま、liveConfig/g.target は旧値、UpdateScenes は呼ばない。SI-6 の再検査がずれた対象への書込みを止める。次の通常保存の成功で全 Scenes とともに liveConfig/g.target/obs の名前がそろう |
| BW-Q06 改名結果（SI-17） | App.mu 下で書込み・版更新・liveConfig の名前のみ更新→頼んだ core の EnqueueRenameResult。応答を待たない。成功・失敗・Later・前提変更も同じ FIFO。成功の全 Names と ID を運ぶ |
| BW-Q07 再起動/終了 | ApplyRestart は列に入れない。Applying の間に旧 core を停止・flushし新 core を作る。列の close と enqueue は同じ mutex で直列化し、停止後は ErrStopped。未処理通常要求は ErrStopped、改名結果は捨てる。次 core へ転送しない |

停止時の「受理を閉じる」は通常の Stopping の開始、または Run 終了時に行い、既に処理中の1件は完了可能、残りは BW-Q07。
mutex の順は App.mu→settingsMu のみ。core/列側から App.mu を取らない。settingsMu を保持して Machine・publish・I/O・応答待ちをしない。
通常保存と改名結果のファイル順は App.mu と Applying で保証する。通常保存を書いた後に applyLive の投入が遅れても、その間は改名を書けない。
逆に改名を書いたときは App.mu を放す前に投入済みなので、その後の通常保存が追い越さない。core は app の設定版で並べ直さない。

## 4. 設定版と UpdateScenes

| 行名 | 契約 |
|---|---|
| BW-V01 版の発行 | App.mu 下の設定ファイルの Write 成功時にだけ `settingsVersion++`。通常保存の savedSettings に版を写す。失敗・バックアップ・UUID記録保存では進めない。SI-17 の書込み成功にも同じ発行点を使う |
| BW-V02 起動 | app 起動時0。新しい OBS 世代にはその世代の cfg と現在版をセット。再起動しても app 内では巻き戻さない。別プロセスでは WS も新規なので0開始でよい |
| BW-V03 呼出し | UpdateScenes(saved.Version, obsConfig(cfg).Scenes)。開始時切替が無効なら OBS の注意用 Scenes には入れないが core の StartSceneName には必ず入れる |
| BW-V04 入口 | WS.mu 下で version <= 現在版なら何もしない。新しければ版と cfg.Scenes の写しを同時に置換し、接続識別/refresher を写して解放。切断中・接続途中は名前を保存し、次の接続時照合が今の名前を使う。完了時に戻すための地図は写さない |
| BW-V05 完了 | 補助 GetSceneList は lock 外。戻ったら版と接続識別が現在と同じときだけ warnBase/関連警告を公開。lastMap を書き戻さず、ソース注意は公開時点の lastMap から作る。古い呼出しは警告・設定名・ログを上書きせず終了する。refresher の起床は許可発行時に行い、古い names を載せない |
| BW-V06 接続時照合 | checkNames は接続識別を写して問い合わせる。公開時に同じ接続か検査し、lock 内で取れた一覧と今の cfg.Scenes から注意を作る。途中で版が進んでも結果を捨てず、新しい名前を評価する。UpdateScenes の完了は BW-V05 の版検査を保つ。lock 内でネットワークや待ちは行わない |

版は ConfigEpoch/ConnEpoch/GateEpoch と別。SettingsTransaction の Write コールバックで版を発行し、ApplySaved がその保存版を取得する。失敗した Write には版を発行しない。

## 5. sceneDetails と注意

案: `sceneDetails(m, standby, rows, hidden, bindings)` とし、core 内の純粋な名前解決を共有する。
名前非空・地図あり→Unresolvable 優先→Bindings の UUID が Scenes に存在→完全一致の名前検索（同名なら UUID 辞書順）。trim しない。SI-15 の resolveScene と同じ契約を試験する。

| 行名 / 状態 | status・注意の作り方 |
|---|---|
| BW-S01 match | 待機・行の両端を UUID に引いてから Kind/FallbackOf を作る。カメラあり優先、隠した項目を映ると数える既存規則は維持。表示 Name と FallbackOf の親名は現在地図の名前、設定名の先行置換はしない |
| BW-S02 match の親 | 明示行の scene を UUID で親に対応させ、fallback の UUID に親の現在名を載せる。明示行があるが宛先不明なら共通待機へ暗黙で逃がさない。明示行のないカメラ親だけ共通待機へ、親==待機は除く |
| BW-S03 match の missing | OBS 由来 obs.scene_missing を除去。待機と有効 Start の異なる非空名を共有解決し、Unresolvable は scene.unresolvable（「シーン「{name}」は現在の記録から特定できません」）、RenameBlocked は scene.rename_blocked（「シーン「{name}」の設定を直せませんでした」）。OBS にある同名にも専用注意を使い「OBS にありません」は使わない。obs.scene_missing は結び付きも Unresolvable もなく名前でも引けない名前だけ。同名は直せなかった→引けない→OBS にないの順で1件 |
| BW-S04 空地図 | OBS の missing は match のため外すが、新しい missing は作らない。obs.scene_list/obs.map 等の読取失敗は残す。種類は地図の事実だけで、存在しない UUID のシーンを合成しない |
| BW-S05 非match | 直前の接続が match の offline では OBS 由来 obs.scene_missing を外し、core が最後に評価した注意を保持。legacy は従来の OBS 注意。unset/mismatch と gateSent==closed はシーン名注意を表示・ログとも抑止し、コレクションの文を先頭へ。sceneDetails には空表。ベルの非matchは共通入口で未評価として保留 |
| BW-S06 fallback | Machine の ResolveFallbacks が同じ表で作る fallback.scene/target と行番号を使う。core の missing に行の両端を追加して二重に出さない。ベルでの名前単位集約は SI-10/SI-17 |

obs.scene_missing の除去は OBS 由来の列を取り込む所で行い、その後 core の分を足す。全警告を作った後に同 code を消して core の警告まで消す実装にしない。
obs 側の名前照合ログは legacy だけ。match の名前の注意ログは core の評価結果から出し、直前 match の offline でも obs の古い名前照合をログに戻さない。unset/mismatch・門が閉じている間は名前の注意ログを出さない（spec §4.4）。SI-9 で見つかった `The scene "待機" is missing in OBS` の WARN と二重の引用符もこの責務移動で直す。名前の引用は表示時に1回だけ行い、引数には生の名前を渡す。obs.scene_list とソース注意は残す。

### シーンの設定の注意の共通入口（SI-10 v0.2 に合わせる）

シーン条件の入口はloop内の `setSceneNotes(evaluated bool, notes []sceneNote)` に統一する。sceneNote は名前・種類・値を持つ。Skipped・非matchは evaluated=false、評価済み空集合はtrue。できごとは `addEvent(...)`、書込失敗の状態は `setWriteFailed(bool)` で渡す（初回評価前は未知）。SI-16 は最新 Result.Notes とこの評価結果を保持し、SI-17 がベルへの接続を完成させる。

NoteTaken/NoteConflict は理由値を伴う scene_unresolvable、NoteRenameBlocked は変更先・理由値を伴う scene_rename_blocked、NoteRebuilt は一度だけの再結合できごとにする。欠落の対象・出所は BW-D08 と SI-10 の同じ文を使う。行の待機先の欠落は既存 fallback 警告を adapter で名前単位へ変換して同じ setSceneNotes にまとめ、WarningMessages 全体はコピーしない。名前ごとの条件は直せなかった→引けない→OBS にないの優先順、同順位は正規形の辞書順。役割・行番号では増やさず、書込失敗は値なしの独立1件。

status とベルは同じ評価結果・同じ i18n Msg（BW-S03 の専用 code と文、真の欠落は既存文）を使う。SI-10 v0.2 にある「status は Unresolvable も欠落扱い」は本 v0.2 の案Aで置き換える合意事項とし、参照先は今回は変更しない。新しい文は SI-16 で日本語・英語に定義し、SI-17 は文を重複定義しない。

## 6. 不変条件

| 行名 | 不変条件 |
|---|---|
| BW-I01 | 3イベントには毎回非nil全量。古い表を消す時も空を明示。地図/設定の取り込みと門・表の適用を1イベントにまとめ、判断を重ねない |
| BW-I02 | 設定名はファイル保存前に変更しない。同UUID改名は Machine の世代・owner/Stack/Return/Rest/Last/期待/未完了バッチを名前差だけで変えない。実UUID変更・門・他設定の整理は既存どおり |
| BW-I03 | 切断で表と記録を捨てず、設定受信時は最新要約で投影。未知UUIDの空どうしを同値と見なさない。別対象の記録を持ち越さない |
| BW-I04 | FIFO は全要求の順を保ち、通常保存は全 Scenes を運ぶ。待つ側の取消し・遅延が投入順を替えない。core loop は app の lock/OBS/通常保存I/Oを待たない |
| BW-I05 | Applying の解除と liveConfig/g.target 更新は同じ区間。改名結果は元 core だけ。旧世代の列や UpdateScenes が新世代を更新しない |
| BW-I06 | status と Machine は同じ表と名前解決規則を使う。一致中の OBS 由来 missing は採用せず、引けない名前で別UUIDへつながない |
| BW-I07 | メモリの記録が判断の正、保存失敗で巻き戻さない。停止時は最後の revision の保存成功または合計2秒の上限を待って世代を終える。未保存全量は次世代へ引継ぎ、遅い旧 I/O が新世代を巻き戻さない |

## 7. 試験の列（実装時の行名。今回は試験変更・実行なし）

共通fixture: 通常OBS、対象一致、A→D→S、記録と地図、auto/manual の持ち主、期限内の期待と未完了バッチ。待ちは同期用チャネルで制御し sleep に依存しない。

| 行名 / 試験名案 | 入力と検査 |
|---|---|
| BW-T01 NoRenameRegression | 改名なしで既存試験を全実行し緑。SI-5/6 の門、legacy、外の通知・URL・終了も維持。実装時 `go test ./...`、競合分 `go test -race ./internal/core ./internal/app ./internal/obs` |
| BW-T02 QueueConsecutive | core の受信を止め通常要求1/2/3を連続投入。全投入が返信前に戻り、解除後1→2→3で適用・公開・各返信。各中間 Settings を検査し、最新だけ残す実装を落とす |
| BW-T03 QueueWhileWaiting | 要求1の応答待ち中に別要求2を低レベルAPIから投入、2の投入は止まらず順は1→2。製品の SettingsTransaction 経路では Applying 中の保存を409にすることも別assert |
| BW-T04 QueueCancelStop | 受理後ctx取消しでも停止時の未処理解放を除き後で適用、返信でloopが詰まらない。停止/投入競合、残列の ErrStopped、停止後 enqueue 拒否、旧coreの結果を新coreへ移さない。受理後の期限切れで core はあとで反映、app は失敗・旧値のまま、次の保存成功で全値と OBS の名前が収束する。 |
| BW-T05 AllNames | カメラだけ・対象だけ・無効Startの名前だけの保存も Scenes 非nil、全行と順を保持。coreDeps/Settings/Snapshot更新で StartSceneName が欠けない |
| BW-T06 VersionReverse | 版2→版1の呼出しで cfg.Scenes/警告は2。版1を問い合わせ中に止め版2完了→版1完了でも戻らない。同版再送と切断中更新→再接続、古いcheckNamesの遅延完了も検査。checkNames の問い合わせ中に版を進め、公開時の今の名前で注意が出る。UpdateScenes の問い合わせ中に地図を再読し、完了後も lastMap とソース注意が新しいまま。 |
| BW-T07 FinishAtomic | 通常応答前は Applying、成功完了区間で liveConfigとg.targetと状態を同時更新。直後にSI-17相当の名前更新を注入して旧cfgで上書きされない。応答失敗では liveConfig不変 |
| BW-T08 AttachEveryMap | 接続・同値地図の再読・設定に門と全量表が1回添付される。入力mapの後変更でcore/Machineが変わらない。legacy/unset/mismatchではResolveなし、空表。Machine に渡したイベント列で門と表が同じ1イベントに載ることを検査。停止開始後は最後の表、記録不変。 |
| BW-T09 RenameIdentity | 待機中・待機先・手動の3状態で同UUID改名と旧名の新UUID作成。書ける前も正しいUUID、owner/履歴/世代/期待/P保持。同名複数でも記録UUIDを選ぶ（spec §9 Machine の1/3） |
| BW-T10 BindingOnly | 同地図の設定保存で表だけ変更、Unresolvable追加/解除も Machineへ届く。名前で別UUIDを引かない。同UUIDの新名設定では世代保持、UUID変更では世代更新（§9 Machine の2/4/5） |
| BW-T11 OfflineProjection | 切断→記録をSI-17成功相当で移動→新名設定は同UUIDで世代/owner保持→別名保存は世代更新。記録なし/値違いは未登録。行鍵、無効Start、同名異UUID衝突も検査。切断・unset・mismatch・legacy・空地図の各状態で、設定入力ごとに不要行/値違いが消え保存され、行削除→同名再追加で旧記録を拾わない。 |
| BW-T12 StatusBindings | 改名済み待機・行の両端でKind/FallbackOfは正UUID、表示は現名。Unresolvableと欠落の明示行、同名の別UUID、本体が隠したカメラ、空地図を含む |
| BW-T13 WarningSource | matchでOBS由来missingを外し、結び付きで解決できれば警告なし、真の欠落/Unresolvableなら名前ごと1件。fallback警告/obs.scene_listは残り、非matchのSI-5抑止も維持。OBS に同名がある Unresolvable は専用 code のみで missing と二重に出ない。書けない改名中 match→切断でも OBS 由来の旧 missing が復活せず core の注意を保つ。ログも match は core の結果、legacy は obs、不一致・閉門中は名前の WARN なし、引用は1回。全 NoteKind の行き先と status/ベルの文一致を検査。 |
| BW-T14 RecordLifecycle | 無/破損ファイル、Startupの3場合、対象変更、初記録・作り直し保存→再作成で同UUID。遅い保存/失敗/再試行中もloop進行、古いrevisionが新しい保存を上書きしない、停止flush完了。停止用 RestoreAll が終わらず Stopping が上限で戻り ctx.Done へ進む道でも最終 revision がファイルにある（I/O 成功時）。失敗/固まる I/O は進行中待ち込み合計2秒で戻り Error 1行、未保存全量は次世代へ渡る。再起動して反映をまたいで記録が続き、遅い旧世代保存で巻き戻らない。書けた revision の完了通知も検査。 |
| BW-T15 RenameHandoff（SI-17） | 同じFIFOに改名成功→通常保存の4形、通常保存→改名結果、切断時、ID不一致。実際の書込み/控え障壁・ベル・ApplyFailed中のliveConfig部分更新・クラッシュ3時点はSI-17の試験で完成させる |

## 8. spec への質問

- Q1: 採る。設定入力（通常保存・SI-17 の Written）のたび、状態に依らず地図なしで手順0・1を行う。sceneids に整える関数を追加し Resolve と実装を共有する。切断・unset・mismatch・legacy・空地図も含む。spec §5.3・§5.4 への追加案は下記。
- Q2: 記録更新・読み書き・停止 flush と書けた revision の通知は SI-16、控えの障壁とベル・できごとの接続は SI-17。Resolve の全種類の注意は BW-D10・§5 に列挙。task 表もこの分担にそろえる。

## 9. spec に足す文の案（§5.5「core へ渡す列」へ）

> 列は core ごとに持つ、mutex で守った上限なし FIFO と容量1の起床チャネルとする。投入は受け手・I/O・応答を待たず、全量の写しを末尾へ追加する。満杯による破棄・最新値への上書きはしない。通知はまとめてよいが入力はまとめない。loop は先頭から1件ずつ処理する。
>
> 列の入力は通常の SettingsChange または改名の RenameResult のどちらかとする。通常入力だけ容量1の返信を持つ。投入 API と応答待ちを分け、通常の ApplySettings は投入後に設定と公開の完了を待つ。待つ context の取消しは受理済み入力を取り消さない。受理のあとで待ちが切れた通常入力は、停止時の未処理解放を除き core が必ずあとで反映する。app は失敗とし、次の保存の成功が全量を運んで liveConfig・対象・OBS の名前をそろえる。停止開始後は投入を拒否し、未処理通常入力には停止を返し、改名結果は捨てる。新しい core へ移さない。
>
> 書いた順は App.mu と ApplyApplying によって保証する。通常保存は反映中にしてから applyLive で全 Scenes を投入し、応答成功後、liveConfig と世代の対象を替えるのと同じ lock 区間で反映中を解く。改名結果は App.mu を放す前に元 core の列へ投入し、応答を待たない。設定の版は列には載せない。
>
> UpdateScenes は設定の版と名前の写しを受ける。古い版・同じ版を無視し、問い合わせ完了時にも版と接続が現在のものかを確かめてから警告を公開する。接続時の名前照合だけは、接続識別を検査したうえで、版が進んでいても捨てず、取れた一覧と公開時の今の名前から注意を作る。UpdateScenes の完了時には lastMap を書き戻さず、ソース注意はその時点の lastMap から作る。

### §5.2 に足す文の案

> 停止の開始で記録を確定し beginStop で最終 revision の保存を始める。finishStop と Run の終わりの両方で、停止の待ちが切れた道も含め、その保存を進行中 I/O の待ち込み合計2秒まで待つ。親 context の取消しとは独立に数回再試行し、成功または上限で終わる。上限なら Error ログ1行を残し、未保存全量は次世代へ引き継ぐ。遅い旧保存は新世代を巻き戻さない。プロセス終了時は未保存分が失われうる。

### §5.3・§5.4 に足す文の案

> §5.3: 地図を使わない手順0・1は設定の入力のたび、接続・一致状態や地図の有無に依らず行う。sceneids の地図なしの整える関数を Resolve と共有する。
>
> §5.4: 切断・unset・mismatch・legacy・空地図でも、設定入力で手順0・1を行った後の記録を使う。停止開始後は記録を変えず最後の表を添える。

## 変更履歴

- v0.5（2026-12-11）: SI-17 のレビューの決め。ApplySettings は ctx が終わっていても停止していなければ投入し、ctx は応答待ちにだけ使う（BW-Q02・BW-Q05）。
- v0.4（2026-12-11）: 実装のレビュー3回目の決め。控えから戻したときの記録の破棄の範囲（同じプロセスの中）と、保証の外の重なった故障の場合を明記した。
- v0.3（2026-12-11）: 実装のレビュー（Codex sol）I-2 の決め。rename の中で止まった旧世代の I/O があるとき、新世代の保存の完了は待ちうる（loop・受付・停止は待たせない）と明記した。
- v0.2（2026-12-10）: Fable I-1・I-2（案A）・M-1〜M-7、Q1・Q2 の決定と SI-9 の名前照合 WARN を反映。停止保存の上限・全注意の共通入口・設定入力時の整備・版と地図の競合・試験列・task 分担・spec 追加案を更新。
