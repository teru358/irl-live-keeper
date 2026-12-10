# SI-6 — Machine の外の門の表

- 版: v0.2（2026-12-10）。設計案。製品コード・試験の変更、commit は含めない。
- 正: [spec v1.04](../specs/2026-12-09-scene-identity-design.md) §4.1〜4.3・§8 の core/app/obs・§9「門」。
- 境界: [task 表 v1.3](2026-12-10-scene-identity-tasks.md) SI-6。[core 表 v0.2](2026-12-10-core-table-collection.md)、[switcher 門の表 v0.2](2026-12-10-switcher-table-gate.md) を引き継ぐ。
- 本表の型・関数名は実装案。試験の列は実装時の受入条件であり、今回は追加・実行しない。

## 0. 決めた細部

| 行名 | spec にない細部の案と理由 |
|---|---|
| OG-D01 | 外の許可は `collectionView().State == match`。legacy は既存処理へ進む例外。`gateSent == open` を許可に使わない。offline/unset と open が共存するため |
| OG-D02 | 外の遷移の控えを Machine の `gateSent` と別に持つ。対象を取り込む前の表示状態と取り込み後を比べる。offline→match も再依頼の対象。Machine の門が同値でも省かない |
| OG-D03 | シーン選択は補助接続への引き渡しまでを core loop の1入力にする。loop はネットワークを待たず、許可した要求専用の goroutine に渡し、呼び出し元が結果を待つ。登録完了を返した呼び出し側が後で送る方式は使わない |
| OG-D04 | 開門チャネルは世代ごとの容量1の `chan struct{}`。最新の読み取り専用の制御情報を atomic に公開してから非停止で通知する。通知は「再確認せよ」であり、古い地図を載せた送信許可証にはしない |
| OG-D05 | app の URL 処理は専用 `obsInputRunMu` で直列化する。`App.mu` を持ってこの mutex を待たず、OBS 応答待ちも App.mu の外。hook・開門・applyLive の3入口を同じ道へ集める |
| OG-D06 | 反映中は既存の `apply.State == ApplyApplying && apply.Kind == "live"` で判定する。新しい live 専用印は足さず、ApplySaved の変更は不要（SI-7 の SettingsTransaction と共有する既存状態）。起動・新しい再起動世代は除くが、再起動する保存を受理済みの旧世代は OG-U11 により書かない |
| OG-D07 | 通知を反映中に消費したら世代内の `retryPending` を残し、反映完了後にも1回起こす。新対象での applyLive の試行と、完了後の再確認で取りこぼしを防ぐ |
| OG-D08 | 閉中の終了後に同じ core を再開しない。記録は次の起動で一致になったとき通常判断する（switcher 表 D-09）。停止開始後は見張り・URL・選択を新規依頼しない |
| OG-D09 | URL の門拒否は失敗・入力なしと扱わない。印・UUID の控え・送信履歴・既存の注意を維持し、別コレクションの地図で UUID を整理しない。門の注意は core が出す |

## 1. 状態と道の一覧

core の判定元は `internal/core/collection.go` の collectionView（設定・接続・地図）。
名前は大小・空白を含め完全一致。通常接続で Collection が空なら対象あり=mismatch、対象空=unset。
未接続では表示が unset でも外へ送らない。接続 hook が先に来ても core が接続・地図を処理するまでは送らない。

| 行名 / 表示状態 | requestWatch | SelectScene | 終了の戻し | URL 書き換え |
|---|---|---|---|---|
| OG-S01 match | 依頼可 | 引き渡し可 | 従来の戻し・承認 | 明示対象と地図を再比較して可 |
| OG-S02 unset（未接続も含む） | 依頼なし | 拒否 | 生成・送信なし | 印を維持 |
| OG-S03 offline / 接続直後の未確定 | 依頼なし | 未接続として拒否 | 生成・送信なし | 印を維持 |
| OG-S04 mismatch（現在名不明を含む） | 依頼なし | 拒否 | 生成・送信なし | 印を維持 |
| OG-S05 legacy（接続処理済み） | 今のまま | 今のまま | 今のまま | 今のまま。コレクションは比較しない |

legacy は既存の版判定・空地図・各道の条件を残す意味で、すべての要求を無条件に許す意味ではない。

| 行名 / spec §4.2 の道 | 今の場所・所有者 | 判定・作用と SI-6 の境界 |
|---|---|---|
| OG-P01 終了の戻し | core/hide.go `beginStop` → switcher/items.go `onStopping` → executor | SI-4 の生成・Approve の門を使う。core の補助的な直接戻しは足さない。§3参照 |
| OG-P02 管理ページのシーン選択 | core/scene.go `SelectScene`・`selectScene` | 最終判定と HumanIntents 登録・引き渡しは loop 内。事前の一覧読み取りだけは呼び出し側。§2参照 |
| OG-P03 メディアソースの見張り | core/mediawatch.go `requestWatch` → mediaDispatcher → obs/MediaWatch.refresh | requestWatch の依頼直前に表示状態を判定。許可を失えば cancelAll、match または legacy に入ればオンラインの全カメラを再依頼 |
| OG-P04 メディア URL 書き換え | app/settings.go `updateOBSInputs`・applyLive、app.go 接続 hook | 外の goroutine。core の確定情報を写して使い、明示対象と Map.Collection を app 自身でも比較。§4参照 |
| OG-P05 改名の追従・UUID 記録 | spec §5、SI-14/16/17 | SI-6 では実装しない。通常 OBS の match 以外では実行しない契約を申し送る。legacy でもこの新機能は行わない |

§4.2 の残る自動切替・開始時切替・ON/OFF・Hide/Show・バッチ内 RestartMedia・ShowAll は Machine 内で SI-4 が担当。
配信開始/停止、人が押すコレクション復帰は例外。読み取り・カメラ受信・ブラウザソースの配信は続ける。
SI-7 は HTTP の `collection.locked` と API 表、SettingsTransaction を担当。SI-6 は core の拒否を `switcher.ErrInvalidState{Reason: ReasonCollectionLocked}` で返し、HTTP への変換は SI-7 に渡す。
未接続の SelectScene は `obs.ErrAuxUnavailable`、停止済みは ErrStopped、停止中は ReasonStopping。API が offline を通しても OBS 送信の許可にはならない。
SI-16 の設定キュー・全 Scenes・Bindings・UpdateScenes の版管理は変更しない。OBSConnected の型変更も不要。

## 2. core loop 内の順序と外の goroutine

| 行名 / 入口 | 順序・競合の扱い |
|---|---|
| OG-E01 OBSConnected / SceneMapChanged | 旧表示状態を保持 → prepareMap → 新 collectionView → attachGate → Machine.Handle → noteGate → 外の遷移処理 → publish → app 用情報公開・通知。接続時の既存 requestWatch はこの共通処理へ寄せ、二重に呼ばない |
| OG-E02 SettingsChange | **対象更新前に**旧表示状態を保持 → 新対象・設定・URL 取り込み → 必要な ScenesConfigured を1回 → 外の遷移処理 → Settings/Snapshot/制御情報公開 → 通知 → 応答。handle の中で更新後だけ比較すると開門を見逃すので入口全体で扱う |
| OG-E03 OBSDisconnected / 切替途中 | 接続・地図無効化 → 元の切断イベントのみ → cancelAll → offline/unset 情報公開。gateSent は保持、Machine に closed は送らない |
| OG-E04 Online / カメラ入力 | 観測は常に更新。requestWatch の入口で毎回判定。閉中のオンライン移行を失わず、match に戻る時点の sample.Online で再依頼する |
| OG-E05 許可を失う遷移 | match/legacy→unset/offline/mismatch で cancelAll。停止開始でも cancelAll。同値の拒否状態で新規 Watch は追加しない |
| OG-E06 match または legacy に入る遷移 | match または legacy に入る遷移で、現在の地図・オンラインカメラから Watch を再依頼して app に通知。offline/unset/mismatch/legacy→match と offline→legacy を含む。match→match・legacy→legacy の同値更新では再依頼しない |
| OG-E07 SelectScene の事前読取り | 呼び出し側が Scenes を取得し UUID の存在を確かめる（読み取りは門の例外）。その後 cmds に UUID・意図ID・容量1の結果チャネルを渡す。ここまでの Snapshot は最終許可に使わない |
| OG-E08 選択要求の受理 | Cancel は接続・表示状態の検査を通さず常に Machine に渡す（送信はしない。終了済み loop の寿命は従来どおり）。通常要求は loop が停止/接続/表示状態を再検査 → 拒否なら意図を登録せず結果を返す → 許可なら HumanSceneSelected を処理 → 同じシーンなら従来の意図処理を済ませ送信なし → それ以外は直ちに補助要求用 goroutine へ渡す |
| OG-E09 選択の応答 | goroutine が a.SelectScene を実行。ErrAuxNotSent（ErrAuxUncertain 併有を含む）または既存の確実な送る前の失敗は Cancel を cmds へ返す。送った後の不確かでは取り消さない。閉門で消えた意図を結果で再登録しない |

選択の登録と引き渡しの間に別の loop 入力を挟まない。goroutine への引き渡しが spec の境界で、それ以後の閉門で送信を取り消さない。
呼び出し元の待ちを loop の返信と分離し、OBS 応答待ちで loop を止めない。結果返送は停止 context / stopped を選択して goroutine を残さない。
MediaDispatcher は現在の mutex・容量1 notify・カメラ別最新 pending を使う。cancelAll は pending を消し、worker は CancelAll→新しい Watch の順に呼ぶ。
worker が取り出し済みの todo は閉門前に引き渡し済みと扱う。次の CancelAll がそれらも止める。古い todo を CancelAll の後へ再投入してはならない。
MediaWatch の ctx による取消し・Close の待ちを維持する。既に渡した要求の短い隙間は spec §4.2 の許容範囲であり、閉門後の通信の強制取消しは足さない。

## 3. 終了のときの戻し・hidden.json

| 行名 / 条件 | 結果 |
|---|---|
| OG-T01 unset/mismatch で Stopping | SI-4 の onStopping が StoppingReceived を立て、RestoreIssued を立てずバッチなし。core は RestoreAll 待ちを始めず finishStop で残る記録を保存して返る |
| OG-T02 offline / 接続未確定で Stopping | connected=false なので戻しなし。Machine の門の控えが open でも送らない。保存は行う |
| OG-T03 match で Stopping | 現在区切りの Hidden だけを戻す既存 RestoreTrackedItems、BatchDone または StopTimeout。legacy は既存の空地図等の条件どおり |
| OG-T04 戻し生成後・承認前に閉門 | SI-4 の GateEpoch/closed で Reject。BatchDone で待ちを終え、記録を維持。承認済みの1要求は取り消さず、その結果は今の台帳へ |
| OG-T05 停止後に開門 | Watch/選択/URL の新規送信なし。同じ Machine で終了戻しを再発行しない。次の起動で HiddenRestored→一致接続→通常判断 |

hidden.json は `allEntries(HiddenEntries + RetainedEntries)`、鍵は Host/Port/Collection/ContainerUUID/ItemID を維持。
閉門時に空ファイルで上書きしたり、別コレクションの記録を現在名へ付け替えたりしない。resplit は所属先を分けるだけ。
同じ UUID/ItemID が C1/C2 にあっても C1 の記録を C2 で戻さない。C1 の改名でも旧名の区切りに残す。
送信済みの項目応答は元の台帳・元の区切りだけへ適用する。これは別コレクションの記録を門の都合で変更することとは区別する。
保存ファイル全体の時刻・並び・revision は変わり得る。「触らない」は別区切りの各記録の全フィールドが不変であること（未完了の元要求の応答による変化を除く）。

## 4. URL の引数・開門合図・反映の順

現状は updateOBSInputs が対象を受け取らず、違う地図でも UUID 整理や「見つからない」による dropOBSInputMarker まで進む。
また applyLive は URL 更新の**後**に liveConfig を替える。ここで liveConfig を読むと旧対象を使ってしまう。

| 行名 / 接続点（実装案） | 契約 |
|---|---|
| OG-U01 `updateOBSInputs(client any, connected switcher.OBSConnected, targetCollection string, inputSnapshot OBSInputSnapshot)` | 対象と印は OG-U05/U08 で一体に写したものを引数で渡す（内側で新しい印を取り直さない）。通常 OBS は Map!=nil、targetCollection!=""、Map.Collection==targetCollection、View.Setting==targetCollection を必須とする。各書き込み直前に obs の ConnectedMap() も接続中かつ Collection==targetCollection を確認する。拒否なら UUID 整理/探索/SetMediaInputURL*/drop/注意変更をせず印を残す。legacy はコレクション比較だけを迂回する |
| OG-U02 core `CollectionGateOpened() <-chan struct{}` | 世代ごと容量1。閉じて終了を伝える必要はなく世代の ctx で受信側を終える。満杯なら通知を併合、core は app を待たない |
| OG-U03 core `OBSControlView() OBSControlView` | atomic な独立写し。型は `State string; Setting string; ConnSeq uint64; Map *scenemap.Map; Legacy bool; Stopping bool`。Map は clone、外から core の mapCopy を変更不可。初期値は未接続、切断では Map=nil/Legacy=false。loop だけが更新 |
| OG-U04 app.go の世代 worker | 接続 hook の connectedUpdates と開門通知を同じ worker で受ける。hook は起床合図であり送信許可ではないが、hook 由来の試行では e.Map.Collection と対象の一致も必須（通常 OBS）。core の最新 View と obs の ConnectedMap も必ず検査し、前の接続の match で許可しない。世代の core/obs だけを参照し、旧世代の通知を新世代へ移さない |
| OG-U05 worker の許可 | obsInputRunMu 取得後、反映中の判定・世代ごとの対象・obsInputGen と印の中身（URL/旧条件/UUID/送信控え）の写しを、同じ1つの App.mu 区間で行う。反映中は retryPending=true で終了。旧世代の再起動待ちも拒否。それ以外は最新 OBSControlView の match/legacy かつ非停止を確認し、通常 OBS は View.Setting と明示対象も一致必須。この写しを OG-U01 に渡す |
| OG-U06 呼出し用イベント | View の Map/Legacy を使って OBSConnected を組み立てる。ConnSeq は接続の識別・古い作業の検査用で、Machine の門の世代と兼用しない。loop の生フィールドを app が直接読まない |

| 行名 / 追加の検査点 | 契約 |
|---|---|
| OG-U13 URL 試行途中の再検査 | 試行開始時の ConnSeq を保持。各カメラの前と、印消去・UUID 整理・注意更新の直前に OBSControlView を読み直す。ConnSeq が変化、非停止でない、通常 OBS が match でない（legacy は legacy でない）、対象不一致なら処理全体をやめ、未完了の印を残す。補助要求が ErrAuxNotSent（Uncertain 併有を含む）/ErrAuxUnavailable 等の送信前失敗なら残りのカメラへ進まない。印への変更は obsInputGen も照合する |
| OG-U14 保存時の UUID 控え | captureOBSInputUUIDs は通常 OBS の match のときだけ控える。View の対象と保存対象、ConnectedMap の Collection の一致も確認し、App.mu 内で印の世代を照合。mismatch/unset/offline/legacy では既存の控えを保ち追加しない。改名追従の UUID 記録（SI-14/16/17）とは別 |

公開順は「Machine への適用 → 外の遷移処理 → Snapshot と OBSControlView の公開 → 通知」。
制御情報は状態/地図/対象/停止の更新ごとに公開し、通知は match に入る時と legacy 接続処理完了時だけ。通知を先に読んで未確定の値を使う窓を作らない。
hook が core 処理より先なら書かず印を残す。後から来る match/legacy の通知が再確認を起こす。通知処理中に次の通知が来れば容量1に残り、最新状態を再読する。

| 行名 / URL を起こす入口 × 状態 | 引数・順序と印 |
|---|---|
| OG-U07 接続直後に C2、対象 C1 | core 処理前は拒否、処理後 mismatch でも拒否。SetMediaInputURL* なし、印不変。C1に戻れば開門または接続の通知で試行 |
| OG-U08 保存で対象/URL を変える | live 反映中は既存 ApplySaved の apply.State/Kind を使う。applyLive が ApplySettings の成功を待つ → UpdateScenes → obsInputRunMu 取得 → App.mu の同一区間で反映の所属・cfg.OBS.SceneCollection と印の世代/中身を写す → 最新 View で確認 → **cfg.OBS.SceneCollection** と写しを渡して URL 試行。自分の live 反映中という理由では止めない。worker と同じ OG-U01/U13 の検査を通す |
| OG-U09 live 反映中の接続 hook / 開門通知 | worker は書かず retryPending を残す。App.mu を持って core 応答や obsInputRunMu を待たない。applyLive が新設定で試す。書けなくても印は残る |
| OG-U10 live 反映の完了 | URL 試行の mutex を解放 → App.mu 内で liveConfig=cfg・世代ごとの対象の更新・既存 apply 状態の完了への変更を同時に行う → worker を非停止で再度起こす（retryPending を消費）。URL 試行後・解除前の通知もここで拾う |
| OG-U11 起動 / 再起動して反映 | 世代ごとの対象欄を部品起動前にその世代の cfg で初期化し、liveConfig 未登録でも旧世代の対象を読まない。以後は liveConfig の差替えと同じ App.mu 区間で更新する。起動・新しい再起動世代は live 反映中から除き、core 接続処理完了通知から試行可。一方、再起動が必要な保存を受理してから旧世代を止めるまでは、旧世代の worker は書かず印を残し、新世代が接続後に試す |
| OG-U12 反映失敗 / 世代終了 | 失敗時は liveConfig と世代対象を替えず既存 apply 状態を失敗へ変更。retryPending があれば消費して worker を1回非停止で起こす（core と世代対象が食い違えば拒否し印維持）。終了時は worker を ctx で止め待ち合わせる。失敗/終了で印を成功扱いにしない |

専用 mutex の取得後に印を読むため、hook と開門と applyLive が重なっても完了した印で二重送信しない。
更新成功時と、一致地図で正しく探索して入力なしと確定した場合に限り、既存の世代照合つき dropOBSInputMarker を使う。後者は既存の missing 処理。
失敗・応答不明は印と送信 URL の控えを残し、既存の IfOwned/ByOldMatch の所有確認・書き換え済み判定で再試行する。
新しい保存で obsInputGen が変わったら、古い試行の UUID 整理・印消去・注意更新を新しい印に適用しない。送信済み URL の控えは既存の引継ぎ契約を保つ。
反映の受理と URL 試行開始は短い App.mu 区間で順序を付ける。先に試行開始済みなら spec の引き渡し済み扱い、先に反映中なら hook は書かない。
ネットワーク応答まで App.mu を保持しない。引き渡し済み扱いは1本の補助要求に限り、残りのカメラ全体を許可したとは扱わない。
ConnSeq は接続の更新・切断時に進める（古い接続と再接続を区別）。
再検査後、1本の補助要求が飛んでいる間に OBS のコレクションが切り替わる窓は残る。切替では本来の接続の切断に伴い補助接続も落ちるため書けないか、既に書けた場合も未完了の印と送信控えを残し、次の接続で対象と一致したとき所有確認つきで書き直す（現在 URL が同じなら書かない）。以後の要求・印消去は再検査で止める。core 処理が遅れる窓は ConnectedMap と hook の比較でも防ぐ。

## 5. 不変条件

| 行名 | 守ること |
|---|---|
| OG-I01 | 通常 OBS の外の新規依頼は match だけ。未接続・未確定・unknown を gateSent や前の地図で許可しない |
| OG-I02 | 閉門は新規依頼を止め、見張りを取り消す。HumanIntents の消去・GateEpoch・未承認バッチの拒否は SI-4 の1回だけ |
| OG-I03 | 拒否された URL 試行は印と控えを減らさない。成功済みの印は重複通知で再送しない。反映中に消費した通知は成功・失敗の完了時に再確認する |
| OG-I04 | 開門は現在地図・現在オンライン状態で再依頼。owner/スタック/戻り先を復活させず、閉中の配信開始時切替を遅れて送らない |
| OG-I05 | loop は OBS 応答・app・チャネル空きを待たない。App.mu と URL 用 mutex/core 待ちに循環待ちを作らず、可変地図を共有しない |
| OG-I06 | hidden の別区切りは保持。閉門を理由に true を送らず、停止時も全区切りを保存する。legacy の既存動作・配信開始停止の例外を狭めない |

## 6. 試験の列（実装時）

fixture は層ごとに作り、C1/C2 に同じシーン名・入力UUID・ItemID、オンライン監視 A、待機 S、非表示項目、旧URL→新URL の印を置く。既存の偽 OBS は移さず、別パッケージの _test.go を import しない。

- core: internal/core/helpers_test.go の fakeOBS.calls（不足する選択・項目・Restart・配信操作の引数記録は実装時に足す）と MediaWatcher の偽物の Watch/CancelAll 記録で「依頼しない」を見る。
- app: updater の偽物の SetMediaInputURL/IfOwned/ByOldMatch 呼び出し記録（入力UUID・URL・接続のコレクション）と印/UUID/送信控え/注意を検査する。実際の SetInputSettings の通信記録とは区別する。
- obs: internal/obs 内の既存 fakeOBS（ws_harness_test.go）と auxServer.requests()（aux_test.go）を使う結合列 OG-Q15 で、補助接続への要求名・引数・順序と「送る前」の通信0を検査する。必要な記録はこの層の試験内で追加する。

各列は同期点で loop 入力・dispatcher の取消し・応答・保存の処理完了を待つ。見張りの「0」は時計を mediaWatchFirstWait（現行5秒）の先、さらに再検査の待ちの先まで進めてから検査する（core の差し替えの時計を進める列と、実 MediaWatch の時計を進める OG-Q15 を分ける）。短い sleep だけで無通信と判定しない。閉門前に引き渡し済みの要求は別 fixture で境界を検査する。

| 行名 | 入力の列 / spec §9 対応 | 呼び出し記録と状態の検査 | 確かめる層・記録 |
|---|---|---|---|
| OG-Q01 AllPathsLocked | unset/mismatch を各々作り、§4.2の自動逃がし/戻り、開始時切替、ON/OFF、Hide/Show、Restart、ShowAll、Stopping、SelectScene、Online見張り、URL再試行を各独立 fixture で起こす | core のシーン/項目/Restart 呼び出し、MediaWatcher.Watch、app の SetMediaInputURL* が全て0。見張りは mediaWatchFirstWait と再検査待ちの先まで時計を進めてから0を検査。実通信の0は OG-Q15。見張りとURLは別々に試す。改名/UUID記録はSI-14/16/17で追加。SI-4 GT-SQ-01〜03/06/09とI/Oで結ぶ | core: fakeOBS.calls と MediaWatcher の Watch/CancelAll 記録、app: updater の SetMediaInputURL* 呼び出し記録と印・控え。実通信は OG-Q15 |
| OG-Q02 OfflineAndUnknown | match→切断→対象空→元へ→接続未処理hook、空Collectionの接続も別試験 | Watch/選択/URL送信0、印維持。再接続前のowner/戻り先保持。接続確定後のmatchだけ送る。SI-5 CC-SQ11/17対応 | core: fakeOBS.calls と MediaWatcher の Watch/CancelAll 記録、app: updater の SetMediaInputURL* 呼び出し記録と印・控え |
| OG-Q03 WatchTransitions | 見張り待機→対象だけ保存で閉門→時計前進→対象を戻す。地図でC1→C2→C1も別試験 | 取消し確認後の未開始refreshなし（引き渡し済みの要求は除く）、再開時オンラインの各カメラを1回Watch。同値更新で二重Watchなし。取り出し済みtodo→CancelAll→再開の順も検査 | core: fakeOBS.calls と MediaWatcher の Watch/CancelAll 記録（実 refresh の通信は OG-Q15） |
| OG-Q04 SelectRace | Scenes取得を止める→閉門→再開、また意図登録/引き渡し後→閉門→応答/SceneChanged | 前者は選択送信0・意図なし。後者は1要求まで許容し到着でowner/stackなし。ErrAuxNotSent併有ならCancel（閉門中・切断中も Machine が受理して意図を消す）、送信後Uncertainなら取消しなし。停止/context終了で待ち手が終わる | core: fakeOBS.calls と MediaWatcher の Watch/CancelAll 記録 |
| OG-Q05 URLWrongConnect | 印ありでC2接続→hook→core確定→C1へ接続 | C2 向け updater 呼び出し=0、印/UUID/送信履歴不変。C1で対象入力だけ更新し印が消える | app: updater の SetMediaInputURL* 呼び出し記録と印・控え |
| OG-Q06 URLNewTarget | C1→保存で対象C2とURL変更 / C2接続中に対象C1→C2の保存（別試験） | 旧liveConfigを比較に使わない。前者は不一致で0・印維持、その後 OBS を C2 に替える（または対象を C1 に戻す）と書き印が消える。後者は新対象一致で書く。対象だけ保存でもMachine閉開が届く | app: updater の SetMediaInputURL* 呼び出し記録と印・控え、対象保存の門は core のイベント/状態 |
| OG-Q07 ApplyingHook | ApplySettingsの応答前/URL試行後かつ反映解除前にhookと開門通知を投入 | hookからの送信0、印維持、完了後は最新cfgで更新。通知が併合されても最終一致なら取りこぼさず成功入力への重複書込みなし | app: updater の SetMediaInputURL* 呼び出し記録と印・控え |
| OG-Q08 RenameReopen | 切断なしで地図のCollection C1→C2→C1、接続hookは呼ばない | 閉中URL/Watchなし、公開後の開門チャネルで両方再依頼。OBSConnected/SceneMapChanged/対象保存の3入口を別々に確認。満杯通知中の閉→開も最終値を読む | core: fakeOBS.calls と MediaWatcher の Watch/CancelAll 記録、app: updater の SetMediaInputURL* 呼び出し記録と印・控え |
| OG-Q09 RetryAndGeneration | 3入口を同時に待機→解放、URL応答を失う、試行中に新obsInputGen、新世代へ再起動 | 直列処理、成功は1回、不明時の印維持と所有確認、旧世代/旧genで新印を消さない。起動/再起動はApplyApplying表示中でも接続確定後に試行可 | app: updater の SetMediaInputURL* 呼び出し記録と印・控え |
| OG-Q10 StopAndHidden | C1/C2の記録→C1で閉門→Stopping→ファイル読取り→次の起動でC1一致 | 閉中true要求0、C1項目falseのまま、両記録保持、次の起動でC1だけ通常Show。承認前閉門/承認後閉門/終了後開門も別試験（GT-SQ-03/05/19） | core: fakeOBS.calls と MediaWatcher の Watch/CancelAll 記録、hidden 保存ファイル |
| OG-Q11 HiddenOtherZone | C1記録→C2で一致→ShowAll/Stopping、別試験でCollection改名・設定追従 | C1由来のtrue要求0、保存後もC1記録の全フィールド不変。C1へ戻ると通常判断。送信済み応答は元区切りだけ更新（GT-SQ-15〜17） | core: fakeOBS.calls と MediaWatcher の Watch/CancelAll 記録、hidden 保存ファイル |
| OG-Q12 MachineBoundary | 旧シーン/項目/RestoreAllを承認前に閉→開、承認後送る前に閉、送信後遅着 | 前者は開後も送信0、後者は承認済みだけ許容しowner/stackなし。最初から閉じた接続でバッチなし。SI-4 GT-SQ-05/07〜09と結合 | core: fakeOBS.calls と MediaWatcher の Watch/CancelAll 記録 と Machine の承認結果 |
| OG-Q13 StreamException | 閉中StartStream/StopStream→開始状態→開門→Tick | 開始停止は送信・承認可、開始時のSetSceneは全区間0。読み取り/受信は続く（GT-SQ-04）。人のCollection復帰APIはSI-7の例外試験 | core: fakeOBS.calls と MediaWatcher の Watch/CancelAll 記録 |
| OG-Q14 LegacyAndLocks | 対象空/ありでlegacy接続、接続hook先着、live反映/停止との競合 | legacyにCollection取得を追加せず既存挙動。接続処理後、オンラインの各カメラに Watch が1回、同値更新で増えない。core確定前は書かず確定通知で再確認。遅いOBS中もstatus/保存受付が進む。race検査で共有地図/印に競合なし | core: fakeOBS.calls と MediaWatcher の Watch/CancelAll 記録、app: updater の SetMediaInputURL* 呼び出し記録と印・控え |
| OG-Q15 AuxBeforeSend | internal/obs 内で実 WS/Aux/MediaWatch と既存 fakeOBS/auxServer を接続。切断・補助利用不可・送信前失敗、見張りの CancelAll と取り出し済み todo の境界 | 送る前の失敗は SetCurrentProgramScene/SetInputSettings 等の通信0、ErrAuxNotSent の印を確認。実 MediaWatch の時計を mediaWatchFirstWait と再検査待ちの先まで進め、取消し完了後の未開始 refresh の SetInputSettings=0。引き渡し済み1要求は別 fixture | obs: fakeOBS の受信記録と auxServer.requests()、返却エラー |
| OG-Q16 URLReconnectMidRun | 複数カメラで最初の要求の応答前/後、次のカメラ前、UUID整理/印消去/注意更新前で同期し C1→C2 に再接続。送信前失敗も各入口で投入 | ConnSeq 変化で全体終了、後続 C2 向け updater 呼び出し0・未完了印/控え/注意維持。C1に戻ると書く。1要求の飛行中切替は OG-Q15 の切断/不確かな応答と合わせ、成功済みなら同URL重複なしで再確認 | app: updater 呼び出し記録と印/UUID/控え/注意。補助接続の実 SetInputSettings は obs: OG-Q15 の受信記録 |
| OG-Q17 StaleCoreHook | core は C1 match のままループを同期点で止め、obs 側は切断→C2接続→hook。hook/開門/applyLive の3入口で古い View を使う場合を検査 | ConnectedMap の不一致で updater 呼び出し0・印維持。hook は e.Map.Collection 不一致も独立に検査。core が追いつき C1一致で再試行 | app: ConnectedMap と hook を制御する偽物、updater 呼び出し記録と印 |
| OG-Q18 SaveSnapshotBoundary | 印を写す直前の同期点で対象 C2/新URL の保存を受理。逆順も実行。再起動保存の受理後・旧世代停止前にも通知 | 保存が先なら反映中として書かず、試行が先なら旧対象と旧世代/旧内容だけを使い新印を消さない。古い対象と新URLの組合せ0。再起動待ち旧世代の呼出し0、新世代はcfg対象で接続後に更新 | app: updater 呼び出し記録の対象/URL/印世代と印の残存 |
| OG-Q19 FailedApplyAndCapture | live 反映中に通知→失敗、retryPending 消費。match/mismatch/unset/offline/legacy で保存時 UUID 控え | 失敗でも worker を1回起こし、対象不一致なら0・印維持、一致なら更新。UUID の新規控えは match かつ保存対象/最新地図一致の場合だけ、他は不変 | app: updater 呼び出し記録、worker 起床の同期点、obsInputUUIDs/obsInputGen |

実装時の候補: core の collection/mediawatch/scene/hide の差し替え記録試験、internal/obs 内の既存偽OBS結合試験、app の settings/obs_marker/generation 試験。
検証コマンド案: `go test ./internal/core ./internal/app ./internal/obs ./internal/switcher`、競合列は `go test -race ./internal/core ./internal/app ./internal/obs`。

## 7. spec への質問

明白な食い違いはない。worker の live 反映中の試行は抑止する（applyLive 自身は新設定で試行）。起動・新しい再起動世代はこの抑止から除外するが、再起動待ちの旧世代は書かない。OG-D01〜09 と OBSControlView/通知/直列化の形は本表の案であり、spec の確定事項に追加されたものではない。
legacy の接続確定通知は新しいコレクション判定ではなく、hook先着時も既存処理を失わないための配線案。終了後の「次に門が開く」は次の起動と読む（switcher表 D-09と同じ）。

## 8. 履歴

- 2026-12-10 v0.2: Fable レビュー I-1〜I-5・M-1〜M-7 と指揮者決定を反映。URL の接続/保存境界、legacy の Watch、層別の試験記録を明記。spec v1.04 と現行 core/app/obs を照合。
