# switcher「入口 × 状態」の差分表 — SI-4 門の値と GateEpoch

- 版: v0.2（2026-12-10）。設計案。製品コード・試験の変更、commit はこの作業に含めない。
- v0.2: Fable のレビュー（Important 3 / Minor 4）を入れた
- 正: [scene identity spec](../specs/2026-12-09-scene-identity-design.md) v1.0 §0・§4.1〜4.3・§8・§9。
- 範囲: [task 表](2026-12-10-scene-identity-tasks.md) SI-4。core の送出・外の門は SI-3/5/6、結び付きは SI-15。
- 基準: [0c の表](2026-11-22-switcher-table-0c.md)。本文にない行は今のまま。
- 新規行は GT-、試験の列は GT-SQ-、不変条件は GT-INV-。T はすべて SW。

## 0. 決めた細部（spec に明記のない部分の案）

| # | 決めること | 案と理由 |
|---|---|---|
| D-01 | none の意味 | 入力 enum のゼロ値を `GateNone` とし「前の値を保つ」。省略したイベントでも閉門を起こさず、切断中の保存を扱えるため。内部には none を保存しない |
| D-02 | 初期の門 | `CollectionGate=GateOpen`、`GateEpoch=0`。既存の門なし入力を保つため。通常 OBS の最初の接続では core が必ず open/closed を指定する。古い OBS の OBSConnected では GateOpen を渡し、以前 closed でも開く |
| D-03 | 世代 | 閉じる遷移だけで `GateEpoch++`。開く・同値・none は進めない。閉中は対象バッチを作らないので、開く際の加算は不要 |
| D-04 | 閉中の配信開始 | 専用の「あとで切替」印は持たない。`onStreamState` で Streaming と StreamEpoch を更新してから閉門なら終了。開始イベントはそこで消費済みとする |
| D-05 | 未完了 | Pending は消さず BatchDone で解消。開いた後も既存の未完了抑止は適用し、解消後の `jb` で再判断。古いバッチを新世代へ更新しない |
| D-06 | 再送時刻 | 閉じる際に `LastAutoSent`・`LastCandidateSent` を空にする。SceneEpoch は進めず、門の変化で以前の候補の時刻を持ち越さない。項目の再送・失敗・人の表示印は今のまま |
| D-07 | 閉中の地図 | 地図・設定・観測値は更新し、`resplit`・`reconcile`・`refine` による既存の整理は続ける。閉じる処理自体では項目の記録を消さず、表示を戻すバッチも作らない |
| D-08 | 閉中の人の意図 | `HumanSceneSelected` は Cancel を含め状態変更なし・出力なし。通常は core が入口で断るが、Machine でも意図を再登録しない |
| D-09 | 閉中の終了 | `StoppingReceived=true` は保存する。RestoreIssued は立てずバッチなし。終了後に同じ Machine を再稼働する仕組みは足さず、記録は次の起動で門が開いた際に通常判断する |

`Legacy bool` は OBSConnected だけに足す。core の状態判定用であり、Machine がコレクションを判定する材料にはしない。
古い OBS の `OBSConnected` では core が `GateOpen` を渡す（SI-3/5 との契約）。古い OBS の制御抑止は今の版の確かめ（空の地図）が担い、門で二重に止めない。Machine は Legacy から門を判定しない。

## 1. 型の差分と記号

| 対象 | 追加する形（名前は本表の実装案） | 契約 |
|---|---|---|
| 新しい入力型 | `type CollectionGate uint8`、`GateNone=0, GateOpen=1, GateClosed=2` | none は値を渡さない意味。内部状態は open/closed のみ |
| `OBSConnected` | `CollectionGate CollectionGate`、`Legacy bool` | 門は core が添付。Legacy は obs 層から core へ渡す印。この型の変更は SI-4 が担当 |
| `SceneMapChanged` | `CollectionGate CollectionGate` | 地図同値でも門を処理。Legacy は追加しない |
| `ScenesConfigured` | `CollectionGate CollectionGate` | sameConfig の比較項目には加えない。対象コレクションの文字列も Machine の設定比較には加えない |
| 3イベントの予約 | `SceneBindings` は SI-15 で追加 | 本表では実フィールド・型・処理を定義しない |
| `state` | `CollectionGate CollectionGate`、`GateEpoch int` | 初期値は D-02。ConnEpoch/ConfigEpoch/SceneEpoch と独立 |
| `Batch` / `PendingBatch` | `GateEpoch int` | `emit` と `emitItem` の両方で現在値を固定。配信開始・停止も固定はするが検査から除外 |

| 記号 | 意味 |
|---|---|
| E | 今の `expire`。全 Handle/Approve の先頭。期限ちょうどは残す |
| C | `clearOwner`。owner=none、ReturnScene=""、Stack/Rest/Last=nil。現在シーン・項目記録・世代は触らない |
| G↓ | 共通手続きの閉じる処理（§2）。バッチ出力なし |
| G↑ | 共通手続きの開く処理（§2）。新しい状態で `jb`。StartScene は作らない |
| Jg | 門を加味した `jb`（シーン→Show→Hide）。閉中は []。`itemJudge`・`judge`/`decide` の直接経路も同じ門で止める |
| X / Q / P | シーン Expectations / 項目 ItemExpectations / Pending。X と Q は別物 |
| A / D / S | 現在の監視シーン / 別の監視シーンまたは逃がし先 / 共通待機の UUID（0c と同じ） |

各セルは E 後の変化。[] はバッチなし。「今のまま」は既存の入口固有の処理を保ち、判断には Jg を使う意味。
所有権・待機先・期待・未完了の列は独立した観点であり、該当セルを合わせて読む。省略した世代は不変。

## 2. 共通の手続き「門の開け閉め」

実装案: `applyCollectionGate(g CollectionGate, at time.Time) (changed bool, out []Batch)`。
入口ごとの受信値の取り込みと、門の遷移を伴わない従来の処理を分け、判断を二重に行わない。

| 入口 | 共通手続きまで | 共通手続きの後 |
|---|---|---|
| `onConnected` | 取り込み前に `streamDiffers := e.Streaming != s.PrevConnStreaming` を求める。Connected/Streaming/Scene/Map/TransitionMs/StudioMode/HiddenRestoredDone を現行どおり取り込み、streamDiffers なら `StreamEpoch++`、さらに `!e.Streaming` なら `clear(s.UserShown)`。門が変わる道・変わらない道ともこの処理を1回だけ行ってから共通手続き | 門が変化したら共通手続きの結果だけ返す。この道で飛ばすのは PrevConn* 差分による `clearOwner` と `StandbyUUID = PrevConnStandby` の代入だけ。同値/none では従来の持ち主の比較・代入・整理を行い、openなら判断、closedなら[]。ここで StreamEpoch を二重に進めず、UserShown の消去も繰り返さない |
| `onMapChanged` | 未接続・Map=nil の既存の無効入力は除外（有効な門の変化はここでは送られない契約）。旧地図で sameMap を求め、新地図をコピーしてから共通手続き | **sameMap の早戻りより前**に呼ぶ。変化時は結果だけ返す。同値なら既存の Retained 例外・整理・判断 |
| `onConfigured` | 旧設定で sameConfig・renamed・解除条件を求めて保持し、非同値なら新設定・カメラ状態・ConfigEpoch 更新を取り込む。同値でも Fallbacks の並びをコピー。その後に共通手続き | **sameConfig の早戻りより前**に呼ぶ。変化時は結果だけ返す。同値なら既存の renamed/AutoEnabled による C・refine・判断（sameConfig なら従来の早戻り） |

上の「取り込む」は値と、その入口固有の世代更新まで。持ち主への作用・refine・バッチ生成は共通手続きより後にする。
ConfigEpoch は実際のシーン設定変更だけで進む。門だけ変わる保存では進めない。

| # | 条件 | 共通手続きの順序・結果 |
|---|---|---|
| GT-G-01 | g=none または今と同値 | changed=false、何もしない。入口の既存処理へ（現在 closed なら判断は止める） |
| GT-G-02 | open→closed | 門を closed にする → `clearOwner` → HumanIntents=nil → Expectations=nil → GateEpoch++ → LastAutoSent/LastCandidateSent を空にする → 最新地図で resplit → reconcile → refine → changed=true、[] |
| GT-G-03 | closed→open | 門を open にする → `resplit` → `reconcile(at)` → `refine` → `jb(at)` → changed=true。PrevConn* による clearOwner・PrevConnStandby の再代入は通さない（OBSConnected の配信差分の取り込みは行う）。GateEpoch は不変 |

G↓ は `releaseAll` を使わない（SceneEpoch を余分に進めない）。Q・ItemReceipts・Hidden/Retained・Unsent・MAConfirm・Pending を門のために一括削除しない。
resplit は今の接続先と Collection で区切るだけで、別の区切りの記録の中身を書き換えない。reconcile による削除済み項目・実際に表示へ戻った項目の整理は今のまま。
送信済み項目の応答は今の台帳処理で受ける。閉門を理由に rollback や「戻し」を新たに発行しない。
門が変わる入口では共通手続きだけが整理・判断する。同値で closed の OBSConnected でも受信状態と区切りの整理は行うが判断はしない。

## 3. 入口 × 状態（差分）

| # / 入口・門 | 持ち主なし | 自動 | 手動 | 待機先にいる | 期待あり | 未完了バッチあり |
|---|---|---|---|---|---|---|
| GT-CN-01 OBSConnected〔受信 closed、直前 open〕 | G↓、[] | C、[] | C、[] | 現 Scene=S のまま、owner=none | X消去、Q維持 | P維持、後続承認 Reject（配信を除く）。GateEpoch+1 |
| GT-CN-02 OBSConnected〔受信 open、直前 closed〕 | G↑ | 閉じた際に C 済み。復元しない | 同左 | owner=none の待機から判断。以前の戻り先へ戻さない | 閉じる前のXを復元しない | 旧Pは GateEpoch 不一致で Reject。通常の未完了抑止は D-05 |
| GT-CN-03 OBSConnected〔同値/none〕 | open:今のまま / closed:[] | open:PrevConn* 差分等で C / closed:C済み | 同左 | open:PrevConnStandby 含む従来比較 / closed:保持 | Xを再建しない。項目の照合は今のまま | 世代・承認は今のまま＋門の検査。GateEpoch不変 |
| GT-DC-01 OBSDisconnected | [] | owner・K・戻り先保持 | owner・R/H保持 | 現UUID保持、Map・解決UUID消去 | X/Q消去（今のまま） | P保持、ConnEpoch+1。門・GateEpoch不変、PrevConn*保存 |
| GT-MP-01 SceneMapChanged〔門変化〕 | closed:G↓ / open:G↑ | G↓ならC、G↑で復元なし | 同左 | 現UUID不変、新地図で整理 | G↓でX消去 | P保持。閉じる場合だけGateEpoch+1。sameMapでも実行 |
| GT-MP-02 SceneMapChanged〔門同値/none〕 | 今のまま | 今のまま | 今のまま | 地図だけではSceneEpochを進めない | 今のまま | open:Jg / closed:[]、GateEpoch不変 |
| GT-CF-01 ScenesConfigured〔門変化〕 | closed:G↓ / open:G↑ | G↓でC、G↑で復元なし | 同左 | 同じ設定でも門の処理を実行 | G↓でX消去 | P保持。閉じる場合だけGateEpoch+1。sameConfigでも実行 |
| GT-CF-02 ScenesConfigured〔門同値/none〕 | 今のまま | 今のまま | 今のまま | 今のまま | 今のまま | ConfigEpochは現行比較どおり。open:Jg / closed:[] |
| GT-SC-01 SceneChanged〔閉中、送った切替が到着〕 | Sceneを更新、外部到着としてreleaseAll→refine、[] | 閉じる際にC済み。再作成しない | 同左 | Sへ着いてもowner=none | Xは消去済み、ArrivalPlan適用なし | Pは残す。SceneEpoch+1、GateEpoch不変 |
| GT-TK-01 Tick | open:今のまま / closed:[] | 同左 | 同左 | 同左 | Eは行う | E・項目期限の整理だけ。閉中は再生成なし |
| GT-HN-01 手動待機 CmdStandbyOn | open:今のまま / closed:拒否 | 同左 | 同左 | 閉中は切替不要のmanual化特例も不可 | 閉中は追加なし | 閉中は追加なし。ErrInvalidState{Reason: ReasonCollectionLocked} |
| GT-HF-01 手動復帰 CmdStandbyOff | open:今のまま / closed:拒否 | 同左 | 同左 | 閉中はImmediateのauto化も不可 | 閉中は追加なし | 閉中は追加なし、HNと同じ理由 |
| GT-HS-01 シーン選択 HumanSceneSelected | open:今のまま / closed:[] | 同左 | 同左 | 閉中は同一シーン選択でもreleaseAllせず無視 | 閉中はHumanIntentsを積まない | シーン選択自体はMachineのActionではない。core側の拒否はSI-6 |
| GT-HA-01 すべて戻す CmdShowAllCameras | open:今のまま / closed:拒否 | 同左 | 同左 | 閉中はMAFloor/UserShown等を変更しない | Q追加なし | 閉中はRestoreAll追加なし、HNと同じ理由 |
| GT-SS-01 StreamStarted〔閉中〕 | Streaming=true、StreamEpoch+1、[] | 通常はC済み | 同左 | 配信開始時のSetSceneなし | X追加なし | StartStream自体は承認可。StartSceneは生成しない |
| GT-SS-02 StreamStarted〔開いたあと〕 | 新たなfalse→trueなら今のまま | 今のまま | 今のまま | 開く前からtrueなら重複trueは何もしない | 開門がStartSceneを追加しない | 本当に新しい配信開始だけPurposeStartSceneの対象 |
| GT-ST-01 Stopping | StoppingReceived=true | 今のまま | 今のまま | closed:項目を隠したまま | X/Q/記録の既存処理を保つ | closed:RestoreAllなし、RestoreIssuedを立てない。open:今のまま |

Command の拒否は `Handle` の Command 分岐に置く。Stopping の確かめ → 未接続の確かめ → ON/OFF/ShowAll だけ閉門を確かめる → `onShowAll` / `onCommand` の順。未接続かつ closed は既存の `ErrNotConnected`、Stopping が先なら `ReasonStopping` を返す。配信開始・停止は門を見ない。
閉門の拒否には新しい定数 `ReasonCollectionLocked` を使い、`ErrInvalidState.Message()` で i18n の鍵 `api.reason_collection_locked` に引く。日本語・英語は実装の task で足す。API の code `collection.locked` を理由の表示文字列として直接使わない。
拒否は E 後の状態を何も変えず、`LateRelease`・`MAFloor`・`UserShown`・owner/履歴・期待・P にも触らない（関数内で状態を変える前に断る）。
表の StreamStarted は実コードの `StreamStateChanged{Streaming:true}`。配信停止の状態更新・C・StreamEpoch更新も今のまま、閉中の後続判断だけ止める。
`CamerasChanged`・`StudioModeChanged`・`ItemEnabledChanged`・各 RequestDone/BatchDone は観測・台帳処理を保ち、最後の判断を Jg にする。

## 4. Approve の先頭の確かめ

E → Pending の存在確認 → **本表の門・GateEpoch検査** → HumanIntents 等 → 項目/シーンの分岐 → 今の条件。
検査は Action の型ではなく **PendingBatch.Purpose** で分類する。RestoreAll が項目分岐に入る前にも適用する。
門または GateEpoch による Reject では `pb.ManualRejected=true` を立てて `s.Pending[batchID]=pb` に書き戻す（同じ効果の専用印でもよい）。P は消さず、X/Q/予約・記録を新規登録しない。
既存の BatchDone が後始末するが、この印で `BatchDone{Rejected}` の `switch.rejected` を抑止し、LastError は変えない。閉門はコレクションの注意で知らせる。門以外の失敗・却下の通知は今のまま。

| # / 条件 | シーン（StartScene・ON/OFF含む） | 項目 Hide/Show | RestoreAll（手動/終了） | 配信開始 | 配信停止 | RestartMedia（戻り/Show内） |
|---|---|---|---|---|---|---|
| GT-AP-01 closed（世代に関係なし） | Reject | Reject | Reject | 門の検査を除外 | 門の検査を除外 | 親バッチごとReject |
| GT-AP-02 open、pb.GateEpoch≠今 | Reject | Reject | Reject | 門世代の検査を除外 | 門世代の検査を除外 | 親バッチごとReject |
| GT-AP-03 open、pb.GateEpoch=今 | 今のまま | 今のまま | 今のまま | 今のまま | 今のまま | 今のまま（入力部分集合/Skip等） |

配信開始・停止はどの行でも既存の接続・ConnEpoch・StreamEpoch・目的の有効条件を検査し、無条件 Proceed にはしない。
門検査は Skip 判定よりも前。同一シーン・既表示項目でも古い世代なら Skip でなく Reject。
Approve 済みの Action の送信を後から取り消す処理は足さない。同じバッチの次の Action は改めて Approve するので Reject になる。

## 5. 不変条件

| # | INV |
|---|---|
| GT-INV-01 | closed の間、シーン・項目・RestoreAll・それらに含むRestartMediaを生成・承認しない。配信開始・停止は例外 |
| GT-INV-02 | 閉じる前のバッチは開いた後も GateEpoch 不一致で承認しない。古いバッチを現在世代に書き換えない |
| GT-INV-03 | 切断は門・GateEpochを変えず、持ち主・戻り先を保つ（他の入口で実際に設定を変えることによる既存の解除は別） |
| GT-INV-04 | G↑で閉じる前のowner/K/R/H/L/X/HumanIntentsを復元しない。PrevConn*によるclearOwner・PrevConnStandbyの代入を通さない（配信差分の取り込みは除外しない） |
| GT-INV-05 | 閉中に始めた配信のStartSceneは閉中にも開いた後にも出さない。開いた後の新しい配信開始は今のまま |
| GT-INV-06 | 門だけの変化では ConfigEpoch/ConnEpoch/SceneEpoch を進めない。同じ入口に実際の設定/配信変化があれば、その既存世代更新は行う |
| GT-INV-07 | 閉じるだけでは項目を表示へ戻さず、Hidden/Retainedや送信済み台帳を一括消去しない。別Collectionへ記録を移し替えない |
| GT-INV-08 | 3入口のG↑は最新の入力でresplit→reconcile→refine→判断。sameMap/sameConfigでも門変化は省略しない |
| GT-INV-09 | 閉じる前に承認済みの到着が閉中に届いてもowner/stackを作らない。項目応答は既存の記録処理で受ける |

## 6. 試験の列（実装役用）

共通fixture: 接続・配信中、auto有効、A→D→S、Aは監視、Sは待機、対象Collection=C1。
各行は独立試験。指示したowner/K/R/H/L・X・HumanIntents・Pを用意し、出力のPurpose/Actionsと内部状態・世代を検査する。
下記は spec §9「門」のMachine分を全て対応させる。送信境界のI/O記録はSI-6と結合し、ここではApprove結果とイベント列で固定する。

| # | spec §9 対応 / 入力の列 | 期待する検査 |
|---|---|---|
| GT-SQ-01 | 閉中の全内部経路。fixtureは「今のシーンAが不良の監視対象、戻せるHiddenH記録あり」。G↓→CamerasChanged/Tick/Map更新/Studio変更/BatchDone/StreamStateChanged{false}/ScenesConfigured{同値closedまたはnone,auto_enabled=false}/同設定でカメラ削除/ItemEnabledChanged/HumanSceneSelected{Cancel}（各入口で独立試験） | シーン・Show/Hide・Restartバッチなし。回線・OBS状態・設定・項目の観測値は更新。配信停止ではStreamEpoch+1・UserShown消去。設定はclosed/none各々でauto無効・カメラ削除を試す。Cancelも判断に漏れない。GateEpochは閉じた1回分だけ |
| GT-SQ-02 | 同上の人の経路（不良の監視A・戻せる記録あり）。G↓→ON/OFF/ShowAll/HumanSceneSelected（同一/別UUID/Cancel）。Commandは接続/未接続、Stopping有無も個別試験 | 接続中の対象CommandはReasonCollectionLocked、未接続かつclosedはErrNotConnected、StoppingはReasonStoppingが先。Message()はapi.reason_collection_lockedの翻訳。バッチなし、E後の状態を何も変えない（LateRelease・MAFloor・UserShown・owner/履歴・X/Q/意図・Pを含む） |
| GT-SQ-03 | 同上の終了。非表示記録あり→G↓→Stopping | []、StoppingReceived=true、RestoreIssued=false。記録と項目falseを保つ。新しいMachineにHiddenRestored→一致のOBSConnectedを渡せば通常のShow判断ができる |
| GT-SQ-04 | 配信の例外。①非配信→G↓→StartStreamのCommand→Approve→StreamStarted→G↑→Tick→重複StreamStarted。②独立fixtureで配信中・closed・隠した記録あり→StopStreamのCommand→Approve→StreamStateChanged{false} | 開始/停止とも閉中のApprove=Proceed。②の停止状態更新は[]、StreamEpoch+1・UserShown消去。StartSceneは全区間なし（設定済み・解決可能なfixture）。①は開いた後もStartSceneなし |
| GT-SQ-05 | 承認前の却下。openで生成したAutoFail/StandbyOn/Hide/Show/手動RestoreAll/終了RestoreAll→G↓→Approve→G↑→Approve→BatchDone{Rejected}。目的ごとに独立fixture | 全て2回ともReject、旧pb.GateEpoch不変、X/Q新規登録なし。開いた後の世代検査は、この6種の「門とGateEpoch以外の条件ならProceedとなる」fixtureに限定する（OFF/AutoRecoverで代用しない）。pb.ManualRejected=true、BatchDoneまでLastErrorは変わらない。同一シーン/既表示のSkip候補より門検査が先になることは別fixtureで確認 |
| GT-SQ-06 | Restartの抜け道。AutoRecover/ShowのRestartMediaを持つP→G↓→Approve→G↑→Approve | 親PurposeによるReject。RestartInputsや予約の新規作成なし。配信のPは門だけを理由にRejectしない |
| GT-SQ-07 | 承認後・送る前。F(D)またはON(S)のSetSceneをApprove（Xあり）→G↓→送信相当のSceneChanged | 承認済みは取り消さない。G↓でX空。到着でScene更新・SceneEpoch+1、owner=none、K/R/H/L空、[] |
| GT-SQ-08 | 送った後の到着。F/ONをApprove→送信相当→G↓→SceneRequestDone→SceneChanged | RequestDoneでXを復元せず、SQ-07と同じ。閉じて開いてから遅着する場合も古いArrivalPlanを適用しない |
| GT-SQ-09 | つないだ時点でclosed。設定・カメラ・記録あり→OBSConnected{closed,Streaming:true} | 不良監視・戻せる項目・開始時シーンがあってもバッチなし。受信値/区切り更新、ownerなし、GateEpoch+1。closedの再接続でも追加加算なし |
| GT-SQ-10 | 切断。auto/K/Lまたはmanual/R/H→OBSDisconnected→ScenesConfigured{none,同じシーン設定}で対象だけ空→元へ→OBSConnected{open,同一情報} | 切断でConnEpoch+1、X/Q空、門/GateEpoch不変。保存でCなし、同一再接続ならowner/戻り先維持（Lは既存refineの規則） |
| GT-SQ-11 | 対象だけの保存。接続中→ScenesConfigured{closed,同じ設定}→同値closed→ScenesConfigured{open,同じ設定} | sameConfigでも閉じ開く。ConfigEpoch/SceneEpoch不変、GateEpochは+1だけ。G↓でC・X/意図消去、G↑で復元なし |
| GT-SQ-12 | 地図同値。SceneMapChanged{closed,同一Map}→同値closed→SceneMapChanged{open,同一Map} | sameMapで門処理を飛ばさない。SQ-11と同じ世代・消去。地図だけでは現在UUIDを変えない |
| GT-SQ-13 | 開いた際の判断を3入口で別試験。owner/履歴をG↓で消去→最新地図・配信値を用意→OBSConnected/SceneMapChanged/ScenesConfiguredのopen | resplit→reconcile→refine→判断を各々検証。旧区切りの記録を候補にせず、新地図で解決した行先/項目だけを出す。PrevConn*に同一/異なる値を入れても旧ownerを復活させない |
| GT-SQ-14 | 今の状態から開始。旧owner=auto/manual、現SでG↑ / 現Aが新たに不良でG↑（別試験） | Sでは旧戻り先へのAutoRecoverなし。Aでは最新の状態によるAutoFailのみ可。StartSceneなし。旧PありならBatchDone解消後のJgで同じ判断 |
| GT-SQ-15 | 隠した項目。C1でHiddenH・項目false→G↓→Tick（複数回）→同じC1でG↑（カメラOK、Show条件成立） | 閉中false・記録維持、戻しなし。開いた際に通常のShow（必要ならRestart付き）を生成。Approve/応答/表示確認は既存どおり |
| GT-SQ-16 | 別Collection。C1のHiddenH→G↓→Map=C2（UUID/ItemID重複も用意）→G↑ | C1記録はRetainedに保ち、内容をC2へ移さない。C1記録を根拠にC2の項目をShowしない。C1へ戻ればresplitで戻り通常判断 |
| GT-SQ-17 | 閉じる前の項目送信。Hide/ShowのApprove→G↓→ItemRequestDone/ItemEnabledChanged/BatchDone | Q/ItemReceiptsを門で捨てず、現行のP/H/U・区切り別の応答処理。後続の生成は[]。同バッチの未承認ActionはReject |
| GT-SQ-18 | noneと古いOBSの契約。①初期状態→OBSConnected{open,Legacy:true}。②closed→切断→noneの設定保存→OBSConnected{open,Legacy:true} | ①open・epoch=0。②noneの保存ではclosed・epoch維持、古いOBSの接続でopenへ遷移、GateEpoch不変。MachineはLegacyだけで門を判定しない。古いOBSの抑止は版の確かめ（空の地図）が担うことを既存obs試験/SI-3/5で確認 |
| GT-SQ-19 | 閉中の終了後。HiddenH・項目false→G↓→Stopping→同じMachineでG↑→Tick | StoppingReceived=trueのまま、G↑でも[]、Tickでも[]。RestoreIssued=false、記録維持。同じプロセスで再開して戻す動きは足さない |
| GT-SQ-20 | 接続の配信差分。門が変化/同値/noneを各々試し、PrevConnStreamingと受信Streamingが異なる（true→false/false→true）、または同じ。s.StreamingとPrevConnStreamingが食い違うfixtureも用意 | StreamEpochはPrevConnStreamingとの差分があるときだけ+1（+2にならない）。true→falseだけUserShownを消す。同値なら世代・印不変。門変化時はPrevConn*によるclearOwnerとPrevConnStandby代入を飛ばす |
| GT-SQ-21 | 門による通知抑止。openでON/OFF/StartSceneのPを各々作成→G↓→Approve→BatchDone{Rejected} | pb.ManualRejected=trueをPendingへ保存。switch.rejectedを記録せず、LastErrorは変わらない。門以外での既存の失敗・却下通知は維持 |

§9 の「対象だけ変える保存が届く」は上流の送出をSI-5、Machine受信をSQ-11で検証する。
「見張り・URLの再依頼・開門の合図」、Machine外のシーン選択/URL書き換え、偽OBSで全経路の送信ゼロはSI-6。Machine内部の停止はSQ-01〜03・05〜09で対応する。

## 7. spec への質問

現時点で明白な食い違いはない。§0 の D-01〜09 は本表の提案であり、spec の追加要件として確定したものではない。
D-09 は「閉じた Stopping のあと、同じプロセスで門が開いても戻さない。spec の『次に門が開いたとき』は次の起動と読む」。
