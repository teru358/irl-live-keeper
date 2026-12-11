# SI-17 — 改名の書き込みの設計表

- 版: v0.3（2026-12-11）。実装前の案。製品コード・試験・spec・task 表は変更せず、commit しない。
- 正: [spec v1.07](../specs/2026-12-09-scene-identity-design.md) §5.2・§5.5〜5.6・§6.1〜6.2・§8 core/app・§9「改名の書き込み」、[task 表 SI-17](2026-12-10-scene-identity-tasks.md)。
- 引継ぎ: [SI-16 v0.4](2026-12-10-bindings-wiring-table.md) BW-P05・BW-D10・§5、[SI-10 v0.2](2026-12-10-notices-table.md)。表の RW-* は設計・試験の照合用の行名。
- 目的: 設定ファイルを先に書き、控えの UUID と行鍵で記録を移す。保存前も同じ UUID を追い、通常保存・再起動・落ちたあとの起動で別シーンへ取り違えない。

- 変更履歴: v0.3 — コードのレビューの決め: RW-A01b（人の保存の番号 SaveSeq）を足した。status の待機先の行の警告（fallback.scene・fallback.target）は残すが、理由を言わず影響だけの文（「使えないため」）にし、理由は名前単位の共通の注意だけが言う。v0.2 — Fable レビュー I-1〜I-6 と Minor を反映（M-5 は末尾に不採用理由）。I-2 は main に合わせた。

## 0. 決めた細部（spec にない部分の案）

| 行名 | 決めた細部 |
|---|---|
| RW-D01 | core 内に単調な `nextWritingID int`、控えの作成 revision `writingRev`、段階（保存待ち／依頼待ち／結果待ち）、連続回数 `deferredCount`、書込失敗 latch を持つ。id はその core の中で1から発行し再利用しない（Startup は復元控えを消し、結果は元 core にだけ返る）。回数・段階はファイル形式へ足さない |
| RW-D02 | 保存完了 `savedRev >= writingRev` を障壁にする。ただし今も同じ id の控えが存在し、その控えが作成以後の全 revision に同じ内容で含まれる場合だけ。古い完了、破棄前の完了、他世代の完了では頼まない |
| RW-D03 | app の世代ごとに容量1の `RenameRequest` チャネルと専用 worker（`g.wg` に登録）を置く。受付開始は `a.current=g` の commit と `setApply(Applied/Reverted)` の後（`g.wakeInputs()` の所）。起動中の依頼は保持する。core は非停止送信し、満杯なら依頼待ち、取り出し後の起床で再送。loop は App.mu・I/O・応答を待たない。同時の控えは1つ、同じ id の依頼は1回だけ。停止は RW-E08 |
| RW-D04 | 控えの中身は変更しない。通常設定入力・RW-R05 の名前取り込み後、現在要約≠Before なら全段階で控えを破棄する。保存待ち/依頼待ちで一致・非空地図の Resolve.After≠控え.After なら破棄し、その回の候補で新 id の控えを作り直す（RequestWrite の場合だけ）。候補なしなら作らない。破棄は rev++、古い保存完了を無効化し、回数には数えない。切断/不一致/空地図では後者の破棄はしない。結果待ちは地図だけでは破棄せず、既送信の結果は id で扱う。維持した控えは後続保存全量にも同一内容で含める |
| RW-D05 | Later と PreconditionsChanged は合算して5で注意（上限5に飽和）。Failed は即 latch=true。地図の更新・候補の変更・blocked・未知への移行では回数/latchを消さない。id 一致 Written または有効評価で Candidates が空、対象破棄・復元で両方をリセットする |
| RW-D06 | 再起動後の回数は0。復元 notices に書込失敗条件があれば latch と `wfWanted` を復元し、最初の有効な Resolve までは未知。その評価で候補が残るなら blocked だけでも同じ番号で再表示・継続し、候補なしなら消す。StartupApplied は書けたと確定するので latch を消す（新しい成功できごとは作らない） |
| RW-D07 | 成功できごとは控えの `Changes` のうち `From != To` の項目ごと、控えの順に1件。行鍵移動だけの `From == To` は出さない。同じ名前を複数項目で使っていても成功できごとは項目数、条件注意は名前ごと1件。重複結果では再発行しない |
| RW-D08 | 読取・parse・検証・Rewrite・WriteFile の失敗は Failed。要約違いと対象違いは PreconditionsChanged。ディスクの対象も読み直して照合する（liveConfig が古い ApplyFailed 中や手直しから別対象への書込みを防ぐ）。Failed の理由が変わったときだけ Warn 1行（30秒ごとに繰り返さない）。App.mu 内は `windowLogMessageLocked` または世代 logger を使い、再lockする `windowLogMessage` は呼ばない。App.mu 外の手直しとの原子的排他は保証しない |
| RW-D09 | 控え自体の永続化失敗は既存の記録保存の再試行とログに任せ、config 書込失敗回数には数えない。app は呼ばず保存待ちを保つ。status への保存失敗表示は Q4。空パスのメモリ試験だけは明示的な成功擬似通知で障壁を進め、製品のパス設定漏れで障壁を迂回しない |
| RW-D10 | 依頼確定後の切断・不一致だけを理由に設定ファイル書込みを取り消さない。これは OBS への変更ではない。対象・要約・世代は app で再検査する。新規候補は一致の非空地図だけで作る |

## 1. 現行コードとの接点・SI-16 の表との差

| 行名 / 場所（実装時） | 現在の形と SI-17 で足すもの |
|---|---|
| RW-C01 `internal/sceneids/{file,resolve}.go` | `NewWriting(id, before, Result)`、`ApplyWriting(entries, Writing)`、`Resolve(Input)`、`Tidy(names, entries)`、`Startup(file,target,names)` は実装済み。再実装せず使う。NewWriting は改名行の fallback 側の移動も控えに含める |
| RW-C02 `internal/core/sceneids.go` | `ids.res/base/baseOK`、revision、記録投影は実装済み。RequestWrite はまだ保存・依頼しない。控え・段階・回数を追加し、setEntries と同様に控えの追加/削除でも revision を進める |
| RW-C03 `sceneids_store.go` | `SceneIDsStore` と persister、`savedAt/savedWake` は実装済み。`sceneIDsSaved{Rev}` は observe 用の型であり app 向け通知ではない。`onSceneIDsSaved` で savedRev を進める同じ loop が RW-D02 を検査する。通常保存・失敗再試行・停止 flush は SI-16 を使う |
| RW-C04 `internal/core/settings.go` | `RenameResult{ID int, Outcome, Names settings.SceneNames}`、4 outcome、`EnqueueRenameResult`、FIFO は実装済み。受信は現在 observe のみ。実結果の扱いと publish を足す。通常の `applySettings` は配信中 `SettingsAppliedEvent` を出すため、そのまま成功処理に流用しない |
| RW-C05 `core.go` / `notices*.go` / `snapshot.go` | `Deps.sceneNotes` の nil 時は今も `sceneNotesUnevaluated`。既定を `c.evalSceneNotes` へ変更し試験用差替えは維持。`setSceneNotes` / `setWriteFailed` / `addEvent` と共通 `condMessage` は実装済み。`initNotices` の noticeState 読込後に保存済み書込失敗条件から latch/`wfWanted` を戻す。`NoteRebuilt` は既に resolveMatch→addEvent 接続済みなので二重配線しない |
| RW-C06 `internal/settings/scenenames.go` / app | `SceneNamesOf` / `Equal` / `ApplySceneNames` / `WriteFile` を使う。ApplySceneNames は行添字で Rewrite し再parseで after を照合するが、保存の検証は呼出側の責務。通常保存の `SettingsTransaction` は通さず、同じ検証規則を使う |
| RW-C07 `internal/app/{app,settings,wiring}.go` | `applyLive` は常に全 Scenes、版付き UpdateScenes、`finishApplyLive` は liveConfig/g.target/ApplyApplied を同じ lock で更新済み。app は coreDeps で target、共通の SceneIDsStore/NoticesStore を渡す。依頼チャネル・worker・細い書込処理を追加する |
| RW-C08 restore / Discard | `settings.RestoreBackup` は config 復元成功後に scene-ids.json を削除（削除失敗は警告）。app は戻すことを頼んだ時点（受付条件を満たした後）、settings.RestoreBackup より先に SceneIDsStore.Discard する。戻すのに失敗しても捨てたまま（main の `TestRestoreBackupFailureStillDiscardsSceneIDs`、SI-16 v0.4）。notices 容器は捨てない。この復元受付時に生きている世代はない |
| RW-C09 文と code | BW-D10 の status 専用 code 案に対し実装は `notice.scene_unresolvable` / `notice.scene_rename_blocked` を status とベルで共有している。この形を採用。`notice.scene_rebuilt`、`notice.scene_write_failed` も既存。成功用 `notice.scene_renamed`（from/to）は日英に追加する |

実装単位は core の控え・結果処理、app の書込 worker、notices の共通評価接続の3つ。新規ファイル案は `internal/core/sceneids_write.go` と `internal/app/sceneids_write.go`（既存ファイルには呼出接点だけ）。試験は各 package の `sceneids_write_test.go` と app の保存/再起動試験へ置く。今回は作らない。

## 2. 控え → app → 元 core の流れ

提案する接続契約: `core.RenameRequest{ID int, Target sceneids.Target, Before, After settings.SceneNames}`。Deps に世代の送信先と取り出し後の起床を渡す。app は生成時に捕捉した `g` と `g.core` を返却先として保持し、`a.current.core` を結果送信先に引き直さない。slice は境界ごとに深く写す。

| 行名 / 入口 × 状態 | 処理・遷移 | 試験 |
|---|---|---|
| RW-E01 接続/地図/設定 × match、非空、非停止、控えなし | Resolve→Entries/Notes/全量表を採用。控えのない一致の Resolve（接続・地図・設定のどれでも）が RequestWrite なら NewWriting→file.Writing 設定→rev++→writingRev 捕捉→publish で全量保存。名前は before のまま、保存待ちへ。結果処理内の再Resolveは Written の後だけ | RW-T01,02,13 |
| RW-E02 接続/地図/設定 × 控えあり | Resolve は Writing=true。UUID追従・Tidy・注意評価を続け、同時に別依頼は作らない。一致・非空・非Skippedの評価で保存待ち/依頼待ちの After が変われば RW-D04 で破棄→Writing=false で再Resolveし RequestWrite なら新控え。結果待ちの After は維持。維持した控えを後続全量に含める | RW-T02,03 |
| RW-E03 保存完了 × 保存待ち | RW-D02 検査→依頼待ち→送信できたら結果待ち。古い通知・同じ通知は無視。停止中なら送らず控えを flush する | RW-T01,16 |
| RW-E04 地図 × offline/unset/mismatch/legacy/空地図 | 新しい控えは作らない。未評価で注意の番号を保つ。切断は最後の表を保ち、設定入力時は全状態で Tidy 後に記録から投影（接続中の非matchは空表） | RW-T05,13 |
| RW-E05 app worker × 依頼受信 | App.mu 下で元の g の現世代性・停止/取消しを検査。現世代でない/止め始めた世代なら書かず Later を元 core へ投入し、ErrStopped のときだけ捨てる。現在なら A01〜A09。各依頼は結果1件で終え、取り出し起床も元 core にだけ送る | RW-T10,16 |
| RW-E06 通常保存 × 控えあり | FIFO で全 Scenes 取り込み→Before と違う控えは RW-D04 で即破棄→全状態 Tidy→Resolve/投影。対象変更も破棄して id を無効化。後着結果は現在の id で突き合わせる。設定からも控えなしの RequestWrite なら新控えを作る | RW-T03,10 |
| RW-E07 改名結果 × 非停止 | §3 の突き合わせ→名前/記録/表→Machine→Settings/Snapshot/制御情報公開。応答待ちなし。設定名の更新は通常保存と同じ FIFO 内 | RW-T03,05,14 |
| RW-E08 停止開始/Run 終了 | core の送信受付を閉じ依頼を増やさず、App.mu 下でも世代の受付を無効化。worker は `g.wg` で管理し、停止側は `g.cancel()` 後の `wg.Wait()` で待つ。依頼受信/受付開始待ちは `runCtx.Done()` と select。取消し時は送信元閉鎖後の残依頼も Later を元 core に1回ずつ投入し、ErrStopped のときだけ捨てて終了する。core の停止後の未処理結果は既存の停止契約で解放、未決控えは消さず SI-16 の最終保存へ。新世代へ転送しない。取消し後は A09 を呼ばない。App.mu 内の config I/O が戻らない間は停止できず、通常保存/SI-16 と同じくディスク停止は保証の外 | RW-T16,17 |

### app の細い道（手順番号は spec §5.5 と同じ）

| 行名 / 手順 | App.mu の中で行うこと（A09 だけ外） | 試験 |
|---|---|---|
| RW-A01 / 1 | lock→元の世代を検査→ApplyApplying なら Later。それ以外の Apply 状態は書込みを許可（対象などの検査は続ける）。Apply 状態を変更せず、小窓の反映中表示も出さない | RW-T04,06,09 |
| RW-A02 / 2 | 現在の設定（liveConfig）の host/port/collection が request.Target と完全一致か。違えば PreconditionsChanged。Password は対象に含めない | RW-T10 |
| RW-A01b / 1b | 依頼の SaveSeq（core が依頼を送る時点で最後に処理した通常の設定入力の番号）が今の App.saveSeq と違えば、書かずに PreconditionsChanged を元 core へ1件返す。App.saveSeq は人の保存（SettingsTransaction の Write）だけが進め、改名の書き込みでは進めない。SettingsChange.SaveSeq で core へ運び、core は max で覚える。世代の作成時は Deps.SaveSeq に今の値。送信済みの古い依頼が、選び直した別 UUID の設定を上書きする道を閉じる（SI-17 のコードのレビュー1回目 Critical） | RW-T10 |
| RW-A03 / 3 | 最新 raw を読む→config.Parse→ディスクの対象も照合→SceneNamesOf.Equal(Before)。行の数・順、無効 Start も含む。不一致なら PreconditionsChanged。読取/parse失敗は Failed | RW-T02,10,12 |
| RW-A04 / 4 | ApplySceneNames(raw, Before, After)。待機・Start・行の添字に一括代入。名前で検索置換しない。ErrSceneNamesChanged は PreconditionsChanged、他エラーは Failed | RW-T03,12 |
| RW-A05 / 5 | 出力を parse し `ValidateChanged(old)` で通常保存と同じ設定検証を行う。old は A03 の raw を parse した設定（liveConfig ではない）。改名はポートを変えないため bind する `CheckPorts` は呼ばない。資格情報を再生成・並べ替えしない。1件でも不正なら全体 Failed、部分書込みなし | RW-T06,11,12 |
| RW-A06 / 6 | settings.WriteFile（一時ファイル→rename）。失敗は Failed。Backup/WriteBackup は呼ばず、state/config.yaml.bak は不変 | RW-T06,12 |
| RW-A07 / 7 | 成功時のみ a.hash を書込後 bytes へ更新（次の人の保存が bak に取る版）、settingsVersion++。liveConfig の独立した写しの名前項目（待機・無効 Start を含む開始時シーン・待機先一覧）を After から丸ごと作り直し、旧行の添字で合わせない。Enabled・AutoEnabled・カメラ・接続先・他の未反映値は保つ。手直しでファイル≠a.hash だった場合も hash を進め、次保存の bak に世代未作成の版が入る扱いは通常の MarkHash と同じ | RW-T06,07,12,18 |
| RW-A08 / 8 | 同じ lock 内で `g.core.EnqueueRenameResult({ID, Written, 全Names})`。Failed/Later/PreconditionsChanged も id 付きで同じ元 core の FIFO へ。ErrStopped は捨てる。core の返事を待たない | RW-T03,09,10,16 |
| RW-A09 / 9 | unlock 後、成功時かつ runCtx が未取消しなら捕捉した g.obs.UpdateScenes(成功時の版, 名前更新後 liveConfig の写しから obsConfig で作る Scenes)。待機と、有効な場合の開始時シーンを渡す。新世代へ呼び直さない。失敗・Later・前提変更は hash/版/liveConfig/OBS を変えない | RW-T07,15 |

## 3. core の結果の扱い

| 行名 / 結果 × 控えの id | 記録・名前・再試行・注意 | 試験 |
|---|---|---|
| RW-R01 Written × 一致 | ApplyWriting(現 Entries, 捕捉済み Writing) で移動前から一括再構成→控え削除→rev++。全 Names を取り入れ Start 有効時のポインタも更新、Tidy→現地図で再Resolve（切断なら投影）→ScenesConfigured に全量表。回数/latch を消す。成功できごとを RW-D07 で発行 | RW-T03,05,14 |
| RW-R02 Failed × 一致 | 控えを消し rev++、設定名/追従UUIDはそのまま、setWriteFailed(true)。この結果処理では Resolve も即再依頼もしない。次の接続・地図（同値30秒再読含む）・設定の一致 Resolve が RequestWrite なら新 id で再試行 | RW-T06 |
| RW-R03 Later × 一致 | 控えを消し rev++、deferredCount を上限5まで加算、5なら latch=true。この結果処理では Resolve しない。次の接続・地図・設定の一致 Resolve が RequestWrite なら再試行。反映完了の通知だけでは再試行しない | RW-T04,09 |
| RW-R04 PreconditionsChanged × 一致 | 控えを消し rev++、R03 と同じ合算。この結果処理では Resolve せず、次の接続・地図・設定の一致 Resolve が RequestWrite なら再試行。app が読んだ設定を通常入力の代わりに持ち込まない | RW-T02,09 |
| RW-R05 Written × 不一致/控えなし | 記録を控えから移さず、成功できごとも出さない。全 Names は FIFO 順に採用。別 id の控えは、採用後要約≠その Before なら RW-D04 で破棄し、それ以外は維持。Tidy→現状態でResolve/投影→ScenesConfigured→公開。この古い結果自体では回数を操作しない（有効評価で候補なしなら R07） | RW-T10 |
| RW-R06 他3結果 × 不一致/控えなし | 記録・名前・控え・回数・注意を何も変えない。重複結果も同じ | RW-T09,10 |
| RW-R07 有効なResolve × 候補なし | latch=false・回数0→setWriteFailed(false)。選び直し、OBSで元名に戻った場合を含む。候補ありで blocked の場合は「候補なし」ではない。Skipped/非matchで候補なしと決めない | RW-T06,08,11 |
| RW-R08 対象/接続先変更・控えから復元 | entries/writing/候補/表を破棄し回数/latchも消す。id は同じ core 内で再利用しない。接続先は新世代 Startup の Target 比較。控えからの復元は受付時に Discard→RestoreBackup の順で旧保存権限・未保存全量を破棄し、復元失敗でも捨てたまま。同一プロセスでは現世代保存成功までディスクの旧記録を採用しない | RW-T10,17 |

Written の名前取り込みは「名前を新しくする共通処理」を通常保存から分離して使う。カメラ・実行の有効無効・studio設定を変更せず、`settings_applied` を出さない。成功直後の再Resolveが次候補 B→C を作る場合も、(B,uuid) を確定してから次の控えを作る。

## 4. 注意と6b のベルの共通入口

| 行名 / 入力 | 接続と文 | 試験 |
|---|---|---|
| RW-N01 Result.NoteTaken / NoteConflict | buildBase の noteUnresolvable（reason=taken/conflict）→evalSceneNotes→setSceneNotes。status/ベルは condMessage の `notice.scene_unresolvable` を同じ値で使う | RW-T13 |
| RW-N02 Result.NoteRenameBlocked | noteRenameBlocked（to/reason）→同じ入口。重なりの相手 `Reason.Other` も値へ保持し、重なった2名を出す文を日英で用意する（§8 Q2）。候補は全部当てずUUID追従を続ける | RW-T11,13 |
| RW-N03 Result.NoteRebuilt | 現行 resolveMatch の addEvent(evRebuilt, notice.scene_rebuilt, pageSwitching) を唯一の発行点とする。Entries 更新後の同値地図では増えない | RW-T13 |
| RW-N04 欠落 | 待機と有効Startの欠落は buildBase、待機先の行の欠落は既存 fallback adapter の名前から evalSceneNotes へ合流。空待機・無効Startの欠落は除外。WarningMessages 全体やOBS由来missingをベルに流さない | RW-T13 |
| RW-N05 評価の既定 | Deps.sceneNotes 未指定時を evalSceneNotes に替える。matchかつbaseOKのみtrue、評価済み空集合は消去、Skipped/非matchはfalseで番号を保ち非表示/数から除外。status はSI-16通り直前一致の切断時に最後の注意を保持するので、可視性はベルと異なる | RW-T05,13,17 |
| RW-N06 書込失敗 | setWriteFailed(latch)。値なしの独立1件、30秒ごとに増やさず event/last_error にしない。status もベルと同じ「最初の有効評価済み、かつ latch=true」で同じ condMessage(condSceneWriteFailed,nil) を表示。初回評価後は切断/不一致でも既知で表示。`notice.scene_write_failed` は `sceneWarningCodes` に足さない | RW-T06,09,17 |
| RW-N07 改名成功 | addEvent(evRenamed, i18n.New("notice.scene_renamed", "from", From, "to", To), pageSwitching)。文は「シーン『A』の名前が『B』に変わったので、設定を直しました」。初回発行時だけ、最大20件・番号・既読・翻訳はSI-10の入れ物 | RW-T14,17 |

名前条件は pickSceneNotes で「直せなかった→引けない→OBSにない」、同順位は値の正規形で決める。同じ名前が待機/開始/複数行にあっても1件。status の共通評価にも同じ集約を使う（fallback の既存の説明は保つが同じシーン注意を二重に加算しない）。

## 5. 再起動・落ちたとき・保存の寿命

| 行名 / 境界 | 控えと記録 | notices | 試験 |
|---|---|---|---|
| RW-P01 再起動して反映 | ApplyRestart はFIFO外、Applying中は書かない。旧coreの結果未処理なら控え付き全量を最終保存。新coreは config を読んで Startup で要約比較。新しい列へ旧結果は転送しない | NoticesStore はapp共通。latest/seen/できごと/条件を最終保存し未保存全量も次世代へ。RW-D06で失敗条件を照合 | RW-T16,17 |
| RW-P02 控えを書く前に落ちる | 新しい控えなし、configはbefore。最後に保存済みの記録から次の地図で候補を作る | 保存済み notices/既読を読む。改名成功はまだない | RW-T16 |
| RW-P03 控え保存後・config書込前に落ちる | StartupNotWritten（before）→控えだけ削除、Entries維持→次の地図で再候補 | 保存済みの条件/既読を保つ。成功できごとを作らない | RW-T16 |
| RW-P04 config書込後・記録移動前に落ちる | StartupApplied（after）→ApplyWriting→控え削除。行の入替/玉突きでも再び入れ替えず同じUUID。どちらでもないならStartupDiverged→changesに関係する旧/新鍵だけ捨て名前で引き直す | 起動復旧では成功できごとを追加しない。他の保存済み notices は維持。独立2ファイルなので未保存イベントまでの原子的継続は保証しない | RW-T16,17 |
| RW-P05 保存失敗・停止待ち切れ | 記録の保存はSI-16の beginStop/finishStop/Run終了、進行中I/O込み合計2秒・ログ・共通容器を継承。未決控えも含める。古い完了で障壁や新世代を進めない | SI-10の最終保存上限2秒・共通容器を使う。プロセス終了は未保存分を失いうる。旧renameが固まる複合故障の保証範囲はBW-P05のまま | RW-T01,17 |

## 6. 不変条件

| 行名 | 条件 |
|---|---|
| RW-I01 | app 依頼より前に同一控えが永続化済み。保存失敗・古いrevision通知・停止でこの順を破らない。同時の控えは1つ、維持中は別依頼を作らず、破棄/作り直しは RW-D04 に従う |
| RW-I08 | 生きている core への頼みは必ず結果1件で終わる。結果を捨ててよいのは `EnqueueRenameResult` が `ErrStopped` を返したときだけ。a.current の比較や取消しだけで黙って捨てない |
| RW-I02 | ファイル順＝元core FIFO順。通常保存は書込成功→Applying→全Scenes投入→応答待ち→liveConfig/g.target更新と同時に解除。改名はApp.mu下で書込→名前部分更新→結果投入してからunlock。mutex順はApp.mu→settingsMuだけ |
| RW-I03 | core の名前は id 一致 Written 受信まで before、app の名前部分はファイル成功後だけ after。FIFO 待ちの一時差はあるが逆順適用なし。ApplyFailed 中も liveConfig の名前項目全体を After から再構築して書けたファイルと一致させ、行数差を許す。他の値は旧実効値を保つ |
| RW-I04 | ApplyApplying 中は書かず Later、それ以外は許可。finishApplyLive 後に古い cfg を再代入しない。一致接続中/切断中の Written は同UUIDなら ConfigEpoch/owner/stack/戻り先を保つ。次の人の別UUID選択は世代を進める |
| RW-I05 | コメント/キー順/行順を保つRewrite、行の入替/玉突きは添字で一括。人の保存のbakを上書きしない。ApplySaved・反映開始・settings_applied・URL更新の道を呼ばない |
| RW-I06 | 通常保存/改名成功だけsettingsVersionを進める。UpdateScenesはlock外、古い版/同じ版は無視、旧世代のobsだけに送る。coreは版で並べ替えない |
| RW-I07 | 注意は共通Msgと名前ごとの集約、書込失敗は別1件。未知を「消えた」としない。対象破棄後もWrittenの名前だけはFIFOに従うが、旧控えの記録/成功通知は再利用しない |

## 7. 試験の列（実装時に書く試験の行名）

同期はチャネル/偽I/Oで各境界を止め、sleepで順を推測しない。共通fixtureは同UUIDを追う待機owner、Start（有効/無効）、複数fallback行。通常保存は実SettingsTransaction→applyLive経路、改名は実worker→FIFO経路を通す。

| 行名 / 試験名案 | 入力と完成形のassert |
|---|---|
| RW-T01 DurableWritingBarrier | 控えのWrite/Renameを止めてもloop/通常入力は動くがapp未依頼。失敗→再試行成功後だけ1依頼。後続revisionへのまとめ、古い/重複通知、破棄後通知、停止、メモリ試験。保存を止めたまま Z を保存→別UUIDの A を保存→保存を通すと app 依頼なし・記録 uuid9 維持。保存を止めたまま OBS が元名へ戻る→保存を通すと書込み/お知らせなし |
| RW-T02 SaveBeforeRename | 書く前の古名保存はowner維持。一致の非空地図で保存待ち/依頼待ちの After が変わると旧控え破棄→新id再保存→新控えだけ依頼。空/不一致/切断では維持。人が別名/行順/無効Start名を保存したら Before 相違で即破棄（結果待ちも）、RW-R05 後も同検査。ディスクだけの要約/対象手直しは PreconditionsChanged で無書込 |
| RW-T03 WrittenThenNormalFourForms | 改名成功の結果受信を止め直後に通常保存：シーン切替/カメラだけ/対象だけ/無効Start名だけの4形×行入替/玉突き。ファイル順と投入/処理順・各中間全Namesが一致。UUID不変ならowner/世代維持、人の変更は最後の値。偽 EnqueueRenameResult 内で a.mu.TryLock() 失敗、偽 UpdateScenes 内で成功→unlockを assert（競合する別lock取得者は置かない）。配信中に Written 単独では settings_applied が出ないことも検査 |
| RW-T04 Applying | 通常保存の投入前/応答待ち/finishApplyLive直前で依頼し Later・ファイル不変。結果処理内に再Resolve/再依頼なし、解除後の次の接続/地図/設定の一致Resolveで成功。通常保存の反映残処理 UpdateScenes を止め、その保存自身が作った控えを保存完了させると Later がちょうど1回。再起動反映中も書かない |
| RW-T05 OfflineResult | 切断中 Written→記録移動/全量投影→ConfigEpoch/owner/stack/戻り先保持。直後の別UUID選択は世代進行、再接続で正UUID。依頼後にコレクション不一致→Writtenでも閉門維持/OBSシーン切替操作なし、一致へ戻ると記録のUUIDで引ける。非match/空地図もTidy保存、未知で条件番号維持 |
| RW-T06 FailedAndRecovery | 読取/parse/Rewrite/検証/一時書込/rename失敗、古名/正UUID維持。Failed処理内は再Resolveなし、次の一致Resolveで新id再試行。注意はstatus/ベル同文1件、30秒再読で番号不変、理由変化時だけWarn（lock内ログで固まらない）。成功で消える。ApplyFailed中も名前だけ更新し他の未反映値を維持 |
| RW-T07 LiveConfigAtomic | 通常反映完了の直前/直後に改名し古cfgで戻らない。行追加/削除保存の応答待ちを切らせ ApplyFailed→core が遅れて反映→改名：panicなくディスク/liveConfigの名前全体/最終core名が一致。Start.Enabled がディスクと異なっても UpdateScenes は更新後liveConfig由来。他の未反映値は保ち、失敗時は版/hash/名前不変 |
| RW-T08 CandidateGone | 書込失敗後、人が選び直す/OBSが元名へ戻る/対象変更で候補がなくなる→注意と回数が消える。Skipped/非matchでは消えず、blockedだが候補ありでも回数維持 |
| RW-T09 DeferredFive | Later単独5回、PreconditionsChanged単独5回、交互合計5回：一致するidの結果1件を1回と数え、4ではなし、5で1条件。各回は接続/地図/設定の外部入力で候補を作り直す（設定自身が生む Later も含む）。結果処理だけ/反映完了通知だけでは増えない。成功/有効評価の候補なしでリセット、古id/重複結果は数えない |
| RW-T10 TargetAndGeneration | lock取得前の対象/接続先変更は無書込。控え破棄後の古Writtenは記録移動/成功通知なしで名前だけ列順、別id控えはBefore相違時だけ破棄。他結果は無作用。旧世代を新coreへ転送しない。current公開前の依頼は他前提成立なら Apply完了後に Later でなく Written。各依頼につき結果投入ちょうど1回を全ての書かない道（非現世代/停止/取消し/反映中/前提相違/各失敗）でもassert、捨てるのはErrStoppedだけ。受付開始待ち/受信待ち/残依頼ありで取消し→worker join完了、取消し後UpdateScenesなし。lock保持中の対象保存は順に待つ |
| RW-T11 BlockedAllOrNothing | 検証不正の候補1つ/重なりで全候補無書込、両名の注意。片方だけ人が直す→一時Unresolvable→次地図で成功し解消、同UUIDで追い続ける。他名を選ぶまで同じ旧名の選び直しは別UUIDに付け直さない |
| RW-T12 RewriteAndBackup | config.yamlコメント/並びのgolden、行scene入替/玉突きで取り違えなし、無効Start含む。改名だけではbak bytes不変、配信中でもsettings_appliedなし、Apply状態/URL更新なし。改名後最初の人の保存で bak が改名後bytesになる（hash更新を消すと赤）。A03の設定をoldにValidateChanged、CheckPortsは呼ばず、全体失敗でファイル不変 |
| RW-T13 AllResolveNotes | Taken/Conflict/Blocked/Rebuilt全4種、待機/有効Start/行の欠落、空待機/無効Start除外。同名を複数役割/行で使っても条件1件、強い注意優先、status/ベルのMsg/値一致。nil Depsで実評価、評価済み空で消去、Skipped/不一致で非表示/番号維持、作り直しイベントは再読で増えない |
| RW-T14 WrittenAndRenameDuringWrite | A→Bの書込中にOBSがCへ改名→Written後は(B,uuid)、次候補B→C。全Names/公開Settings/記録/Machine更新。一致接続の待機中/待機先滞在中でもConfigEpoch/owner/stack/戻り先不変。成功eventは変更項目数（同名複数項目も別件）、行鍵移動だけはなし、重複結果で増えない |
| RW-T15 UpdateScenesReverse | 通常保存と改名のUpdateScenesを逆順呼出/逆順完了しても最新版を保つ（問い合わせ中の接続/地図変更はSI-16の防護を維持） |
| RW-T16 RestartAndCrashThreePoints | 控え保存前/保存後config前/config後記録移動前で中断→新core起動。before/after/どちらでもない全比較、入替/玉突きを二重適用せずUUIDを検査、Startupは成功eventなし。ApplyRestart中の未処理結果も同じ復旧 |
| RW-T17 StoresAcrossRestartRestore | 未決控え＋latest/seen/条件id/成功eventを再起動して継承。保存失敗/停止待ち切れでも共通容器から続き、旧完了で戻らない。復元失敗条件は初評価までstatus/ベルとも未知→候補あり（blockedだけも）同id継続、なしで消去。RestoreBackupは要求受付時に控え/記録/未保存全量/旧保存権限を破棄し、復元失敗でも維持（TestRestoreBackupFailureStillDiscardsSceneIDs と同じ）。notices/既読は維持。削除失敗でも同一プロセスで旧記録を採用せずログ。プロセス再起動の保存済みnoticesも検査 |
| RW-T18 Draft409 | シーン切替ページを開いたhashを保持→改名成功→古い下書きの実API保存が409 settings.hash_conflict、ファイル不変。再読で新名、fallback配列は丸ごとrebaseする既存仕様を維持 |

実装時の検証コマンド案: `go test ./internal/sceneids ./internal/settings ./internal/core ./internal/app ./internal/web` → `go test -race ./internal/core ./internal/app ./internal/obs` → `go test ./...`。今回は設計文書のみなので実行しない。

## 8. spec への質問（確認待ちの論点。実装用の暫定案は上に固定）

- Q1: §9 の「対象を変えたあと古い結果を使わない」と§5.5の「id不一致でもWrittenなら名前だけ取り入れる」は字面が異なる。§5.5を優先し、使わない対象を記録移動・成功event・回数操作に限定する案（RW-R05）。世代が替わっても結果は元 core にだけ投入し、ErrStopped なら捨てる。新世代へ名前を取り入れない。
- Q2: §5.3は重なりの2名と変更先を示す文だが、現行 `notice.scene_rename_blocked` は一般文で buildBase は Other を落としている。SI-16の共通Msg/codeを維持しつつ値と日英文を補う案（RW-N02）。成功の項目ごとのeventと条件の名前ごと1件は区別する。
- Q3: §6.2の書込失敗は初回評価まで未知。その後の候補ありでの継続は現在のwfWanted初期値falseのままだと消える。RW-D06のように復元条件からlatchを戻す案。連続5回の回数まで世代間保存する規定はないため0からとする。
- Q4（M-1）: scene-ids.json の保存失敗中、改名を頼めないことを status に1行出すか。現状はログのみ。暫定は RW-D09 の障壁・既存再試行を保ち、config 書込失敗条件とは分ける。
- Q5（M-6）: 同一 (from,to) の成功文が複数項目で並ぶのを1件へまとめるか。暫定は spec/SI-10 通り項目ごと別番号（RW-D07/N07）。

## 9. spec に足す文の案

> §5.5: 控えを作成したrevision以上の保存完了を、同じ控えが現在も残っていることと合わせてcoreのloopで確かめてから、appへ1回だけ頼む。後続の保存全量にも同一控えを含める。保存失敗中と停止開始後には頼まない。控えを捨てたあとに古い完了が届いても頼まない。
>
> §5.5: 通常設定入力と id 不一致 Written の名前取り込み後、現在要約が控えの Before と異なれば即破棄する。保存待ち/依頼待ちの一致・非空地図で After が控えと異なれば破棄し、その回の RequestWrite があれば新 id で作り直す。候補なしなら作らず、切断/不一致/空地図だけでは破棄しない。破棄で revision を進め、回数には数えない。結果待ちは地図だけで破棄せず、既送信結果を id で突き合わせる。
>
> §5.5: 控えのない一致の Resolve は、接続・地図・設定のどれが入口でも RequestWrite なら控えを作る。結果処理内で再Resolveするのは Written の後だけで、Failed・Later・PreconditionsChanged では行わない。保存自身の入力からも、反映残処理中に Later を1回受けうる。
>
> §5.5: 「あとで」と「前提が変わった」の回数は合算し、候補が変わっただけではリセットしない。候補があって当てられない場合と、地図がなく分からない場合は「候補なし」にしない。id不一致のWrittenは名前だけ列の順に取り入れ、記録移動・成功のお知らせ・その結果を理由とした回数の更新を行わない（再評価で候補なしならリセット）。
>
> §5.5: 生きている core への頼みは必ず結果1件で終わる。捨ててよいのは EnqueueRenameResult が ErrStopped を返したときだけ。worker は世代の commit と Apply 完了後に受け付け、停止時の残依頼も元 core へ Later を返す。待ちは取消し可能とし、取消し後 UpdateScenes は呼ばない。config I/O が固まった間の停止は保証の外。
>
> §5.5: app はファイルから読んだ接続先とコレクションも照合する。成功できごとは名前が実際に変わった項目ごとに出し、行の鍵だけを移した項目には出さない。失敗や再試行をできごとには加えない。
>
> §5.5: 検証の old は読み直したファイルとし、ValidateChanged を使う。ポートを変えない改名は CheckPorts を呼ばない。成功後は liveConfig の名前項目全体を After から作り直し、添字で旧行へ合わせない。他の実効値は保ち、UpdateScenes の名前は更新後 liveConfig から作る。hash は次の人の保存が改名後 bytes を bak に取れるよう更新する。
>
> §5.2: 控えから戻す要求の受付時に記録の保存容器を Discard し、その後に設定を復元する。復元失敗でも捨てたままとし、notices は維持する。
>
> §6.2: 再起動で保存から戻した書込失敗条件は、最初の評価まで status/ベルとも並べず、評価で候補が残っていれば blocked だけでも同じ番号で続け、候補がなくなった、または控えの比較で書けたと分かったなら消す。連続回数は新しいcoreでは0から数える。起動復旧では改名成功できごとを追加しない。
>
> §5.3・§6.1: statusとベルのシーン注意は同じ評価結果と文の番号・値を使う。条件は名前ごとに1件、書込失敗は値なしの別1件とする。重なりの注意は変更先と重なった相手も示す。ベルは未評価中に条件の番号を保ち並べない。

## 10. レビューへの答え

- I-1〜I-6: 指揮者の決めを採用し、遷移・不変条件・試験案・spec 追記案をそろえた。I-2 は main/SI-16 v0.4 を正とする。
- M-1・M-6: 提案通り Q4・Q5 に追加。未決の間の扱いも固定した。
- M-2〜M-4・M-7〜M-13: 採用（検証・状態・名前の出どころ、ログ、試験、可視性・復元、id、hash、spec 追記案）。
- M-5: 不採用。依頼の上書きは、生きている元 core へ結果1件を返す RW-I08 と両立しない。容量1チャネルと取り出し後の起床を保ち、古い依頼も結果で閉じる。
