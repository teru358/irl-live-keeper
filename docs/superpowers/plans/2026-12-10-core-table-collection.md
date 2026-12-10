# core「コレクションの状態と門の値」の表 — SI-5

- 版: v0.2（2026-12-10）。設計案。製品コード・試験の変更、commit は含めない。
- 正: [spec v1.04](../specs/2026-12-09-scene-identity-design.md) §0・§4.1〜4.4・§8・§9「コレクションの状態」。
- 境界: [task 表](2026-12-10-scene-identity-tasks.md) SI-5。[switcher 門の表 v0.2](2026-12-10-switcher-table-gate.md) の入力契約を使う。
- SI-5 は core の判定・Machine への入力・status・注意の表示まで。Machine 外の送信の門は SI-6、API の断りは SI-7。
- 本表は設計の成果物であり、実装開始の指示ではない。試験の列は後の実装時の受入条件。

## 0. 決めた細部

| # | 決めたこと（レビュー後の指揮者の決定を反映） |
|---|---|
| CC-D01 | `collection` は今の接続で確かめた名前だけ。切断・古い OBS・不明は空文字。最後の名前を現在値として残さない。JSON の3項目は常に文字列で、省略・null にしない |
| CC-D02 | 表示状態と Machine への入力を分ける。未接続なら未指定でも入力は GateNone。起動時の ScenesConfigured も GateNone。Machine の初期 open を変更せず、最初の OBSConnected で必ず明示する |
| CC-D03 | `Deps.SceneCollection string`、`SettingsChange.SceneCollection *string`（nil=変更なし、空への変更は空文字へのポインタ）。core の現在値は `collectionSetting string`。文字列を trim・大小変換しない |
| CC-D05 | web の変更のまとめへの今の名前の配線は SI-7 に回す。SI-5 はその情報源となる Snapshot を完成させる。SI-7 の渡し方は §4 で固定する |
| CC-D06 | 注意の抑止は、表示状態 unset/mismatch または core の控えの門が closed のとき。シーン名と地図由来のソースの注意を外す（code は §5）。古い OBS の注意は今のまま |
| CC-D07 | 通常 OBS の接続中に Map=nil / Collection="" が来た場合、対象ありなら mismatch/closed、対象なしなら unset/closed。前者は obs.collection_unknown を出し、架空の現在名を入れた不一致文は出さない |
| CC-D09 | core が「最後に Machine に渡した none でない門」を控える。初期値は GateOpen（Machine と同じ）。3入口の送出時に open/closed なら更新し、none・切断では保持する。Machine の Snapshot に項目は足さず、switcher は変更しない |

## 1. 読み取る値と判定の順

現状の `internal/core/core.go` の `connected`・`mapCopy` を使い、同じループ所有の `legacy bool` と `collectionSetting` を足す。
`legacy` は OBSConnected.Legacy から取り込み、OBSDisconnected で false にする。別 goroutine から WS の値を読んで判定しない。
`known := connected && !legacy && mapCopy != nil && mapCopy.Collection != ""` とする。
`collection := mapCopy.Collection` は known のときだけ。それ以外は `""`。シーンの数が0でも Collection があれば known。

| 優先 | 条件（上から最初の1行だけ） | 状態 / collection_state | 接続中の門入力 | 不明なもの |
|---|---|---|---|---|
| 1 | connected && legacy | 古い OBS / legacy | GateOpen | コレクション名。対象が空でもこの行が先 |
| 2 | collectionSetting == "" | 未指定 / unset | GateClosed | 接続していなければ現在名 |
| 3 | !connected | 未接続 / offline | — | 現在名。切替途中も含む |
| 4 | known && collection == collectionSetting | 一致 / match | GateOpen | なし |
| 5 | known && collection != collectionSetting | 不一致 / mismatch | GateClosed | なし |
| 拡張 | connected && !legacy && !known（対象あり） | 不一致 / mismatch | GateClosed | 現在名。不一致の断定文は出さない（CC-D07） |

**門入力の最終規則:** 上表の状態を求めた後、`!connected` なら必ず GateNone に上書きする。
従って offline→none、接続中 unset/mismatch→closed、match/legacy→open。未接続 unset も none。
GateNone は「前を保つ」。core の控えの門は open/closed の2値であり、表示状態の unset と控えの open が未接続中に共存してよい。Machine の内部値を読み取らない。

| 名前を知る入口 | core の扱い |
|---|---|
| 本来の接続の OBSConnected | SI-3 の Legacy と、最初の Map.Collection を使う。通常の地図は `GetSceneCollectionList` で読まれる。Legacy なら Collection を見ない |
| CurrentSceneCollectionChanging | core に生イベントは来ない。obs の `beginSwitch` が既存の要求用 gate と補助接続を閉じ、OBSDisconnected を出す。core は名前を無効にし、Machine の門は変えない |
| CurrentSceneCollectionChanged | obs が読み直して OBSConnected を出してから新しい名前を採用。Changed だけでも beginSwitch により切断扱いになる。生イベントの名前を先取りしない |
| 30秒ごとの SceneMapChanged | `prepareMap` が受理した新地図の Collection を使う。コレクションの改名をここで検出。名前だけ違う地図を同値として捨てない |
| 未接続・読み直し待ち | 現在名は unknown。設定にある対象名や前の地図から推測しない。Aux.CollectionList は一覧用であり、この判定の情報源にしない |

通常 OBS の接続の読み取り失敗は obs 側で再試行される。完全な地図の取得に失敗して一覧だけに縮退しても、`readSceneListOnly(..., false)` は Collection を読む。
そのため CC-D07 は通常の縮退地図を不一致とみなす決めではなく、名前自体を失った入力の防御である。

## 2. 門を添える場所と順序

実装案: `internal/core/collection.go` に判定用の `collectionView`（State/Name/Known/Gate）と、その算出を集める。
判定結果は入力ごとに1回作り、イベント・Snapshot が同じ結果を使う。Machine や web に対象と地図を再比較させない。
Machine が受け取るのはすでにある CollectionGate。Legacy から Machine 自身で門を判定しない。

| 入口 | 取り込みから送出までの順序 |
|---|---|
| New | Deps の対象・名前設定を保持 → 未接続として判定 → 最初の ScenesConfigured{GateNone} → HiddenRestored → 最初の Snapshot |
| OBSConnected | prepareMap で connected/mapCopy 更新、Legacy 取り込み → 状態算出（prepareMap の直後、requestWatch より前）→ 既存の requestWatch → 元イベントの CollectionGate を置換 → Machine.Handle と控え更新 → publish |
| SceneMapChanged | prepareMap の未接続/nil除外と Enabled 重ね合わせ → 新 mapCopy で状態算出 → 元イベントの門を置換 → Machine.Handle と控え更新 → publish |
| SettingsChange | 対象・Scenes・カメラ・URL を取り込み → 状態算出 → 全部を含む ScenesConfigured を必要時に1回送る → Settings の写し更新 → publish → 応答 |
| OBSDisconnected | prepareMap で connected=false/mapCopy=nil、legacy=false → 元の OBSDisconnected だけを Machine に渡す → publish。閉門イベントは足さない |

「必要時」の条件は `v.Scenes != nil || v.Cameras != nil || 門が変わる` の1つだけ。
「門が変わる」は新入力が none でなく core の控えと異なること。none は変更に数えない。
対象だけの保存で Scenes == nil のときは core の現在の写し（previous.Scenes）を使う。
対象保存時の ScenesConfigured は新設定と新門を**同時に**1回だけ渡す。
接続・地図の入口は新地図と門を元イベントだけで同時に渡す。ScenesConfigured を重ねない。
切断と同値の門は控えを変えず、シーン・カメラ入力もなければ ScenesConfigured を送らない。
SI-16 が足す SceneBindings の変更条件は同じ送出条件に OR で加えるが、SI-5 では型・結び付きを実装しない。

## 3. Deps・SettingsChange・app の接続点

| 変更予定の場所 | SI-5 での形と責務 |
|---|---|
| `internal/core/core.go` / 新 `collection.go` | Deps.SceneCollection。現在対象・Legacy・控えの門・判定結果をループ内で保持。handle は prepareMap の直後、requestWatch より前に状態を算出し、Machine.Handle の前に門を添える |
| `internal/core/settings.go` | SettingsChange.SceneCollection *string を cloneChange で値ごと複製。Settings.SceneCollection string も足し、現在設定の写しに残す |
| `internal/core/settings.go` applySettings | 新対象を先に保持し、Scenes=nil なら前の全 Scenes を使う。門だけの変更であっても ScenesConfigured を送れるよう条件を広げる。対象名を Machine の sameConfig へ入れない |
| `internal/app/wiring.go` coreDeps | cfg.OBS.SceneCollection → Deps.SceneCollection |
| `internal/app/settings.go` applyLive | SceneCollection のポインタを足すだけ。Scenes・カメラの差分省略は現行どおり |
| `internal/core/snapshot.go` | §5 の項目と注意。OBSStatus を Snapshot.Render の埋め込み経由でも失わない |
| `internal/app/gui.go` / `internal/gui/model.go` | WindowState は同じ生 Snapshot を渡す。Build がコレクションの Msg を窓の言語で直し、注意のいちばん上に置く |
| `internal/i18n/codes.go`・`locales/ja.json`・`en.json` | §5 の新規3鍵を登録。obs.legacy 等の既存文を作り直さない |

開始時シーン名の列の形と `applyLive` が Scenes を省かない変更は SI-16 の仕事。本表では先取りしない。

## 4. web の変更のまとめへの配線（実装は SI-7）

SI-5 の成果物では `ClassifyChanges` の現在の unknown 呼び出しを変更しない。API の実装と同じ SI-7 で次を行う。
`web.SettingsStore` に `OBSCollection string` / `OBSCollectionKnown bool` を追加し、app の SettingsTransaction が App.mu 内で現在世代の core.Snapshot() を1回読む。
known は `snapshot.OBS.Connected && state != legacy && collection != ""`。unset でも現在名があれば known=true。
世代なし・切断・古い OBS・不明は false。対象名ではなく OBS の現在名を渡す。
web/settings.go の保存/preview 共通の ClassifyChanges 呼び出しに `settings.WithOBSCollection(store.OBSCollection, store.OBSCollectionKnown)` を添える。
App.mu の内側で pageBackend.Snapshot() を呼び直す方式は採らない（同じロックを取り直す危険がある）。core の atomic Snapshot を直接読む。
これは変更のまとめ用の読み取り情報。後の保存や OBS 制御の可否を保証する値として使わず、core は反映時の最新状態で判定する。

## 5. status・注意・小さな窓

OBSStatus に次の3フィールドを追加する。タグに omitempty を付けず、空でも出す。collection の一覧や門の enum は status に追加しない。

| Go / JSON | 型と値 |
|---|---|
| CollectionState / collection_state | string: legacy / unset / offline / match / mismatch のいずれか |
| Collection / collection | string: known の現在名、unknown は "" |
| CollectionSetting / collection_setting | string: 今 core が反映済みの対象。空は未指定 |

例（他の既存 obs 項目は省略して示す）:
```json
{"obs":{"collection_state":"mismatch","collection":"外配信","collection_setting":"本番"}}
```
切断して対象ありなら `offline,"","本番"`、対象なしなら `unset,"",""`。legacy は対象の有無を問わず `legacy,"",対象`。
接続中 unset で名前が判明していれば `unset,"外配信",""`。3項目は Snapshot.Render の返り値にもそのまま残る。

| 新しい i18n の鍵 / Values | 日本語（unset/mismatch は spec §4.4、unknown は本表の文案） | 英語案 |
|---|---|---|
| obs.collection_unset / なし | OBS のシーンコレクションを選んでください。選ぶまで、自動の切替は止まっています | Select an OBS scene collection. Automatic switching is paused until you select one. |
| obs.collection_mismatch / current, setting | OBS のシーンコレクションが『{current}』になっています。設定のコレクションは『{setting}』です。自動の切替を止めています | OBS is using scene collection “{current}”. The configured collection is “{setting}”. Automatic switching is paused. |
| obs.collection_unknown / なし | OBS のシーンコレクションの名前を読めません。自動の切替を止めています | Cannot read the OBS scene collection name. Automatic switching is paused. |

- publish が OBS.Warnings の先頭にコレクションの Msg を1件だけ置く。unset は未接続でも出す。既知 mismatch だけ不一致の文を出す。match/offline/legacy は追加しない。
- 名前不明 mismatch は obs.collection_unknown を先頭に1件出し、不一致文は作らない。対象なしは未指定の注意だけ。unknown 用の架空の名前や新たな接続問い合わせは足さない。
- シーン名の注意は publish の組み立て段階で除く。Machine の FallbackWarnings → `fallback.scene`/`fallback.target`、core の `obs.standby_unset`、WarningMessages 由来の `obs.scene_missing`/`obs.scene_list` が対象。
- 除く条件は CC-D06。元の Machine や obs の注意の配列は変更せず、core の独立した Snapshot に採らない。取得失敗でもシーン以外の `obs.map` は残す。
- 同じ条件で地図・シーンの項目から作るソースの注意も除く。抑止する code の全一覧: `fallback.scene`、`fallback.target`、`obs.standby_unset`、`obs.scene_missing`、`obs.scene_list`、`obs.source_missing`、`obs.legacy_url`、`obs.stale_credentials`。
- Studio Mode、読み手が遅い、hidden、MediaMTX、`obs.map` など、上の一覧以外の注意は残す。
- legacy は既存の `obs.legacy` を保ち、未指定/不一致の文は出さない。古い OBS にコレクション名を問い合わせない。
- 一致の間の obs.scene_missing を第5.3節の UUID 判定の注意へ置き換える作業は SI-16。SI-5 で一致中の既存シーン名注意を先に全廃しない。
- Snapshot.Render(lang) は今の Warnings→[]string の道で3鍵も訳す。生 Snapshot の Msg・Values を変更しない。空の warnings は []。
- 小さな窓は WindowState の生 Snapshot から同じ Msg を読む。gui.Build は code（obs.collection_unset / obs.collection_mismatch / obs.collection_unknown）で拾う。反映中・失敗の上書きと重なりの除去のあと、credentials_reset を足す前にコレクション文を前置する。二重掲載しない。
- 窓では safe 処理と既存の改行変換を通す。長い名前（256 rune、引用符・改行を含む）の折り返しと高さも確認する。管理ページの先頭配置・ボタンは SI-8、ベルの番号・既読は SI-10/11。

## 6. 入口 × 状態 → 次の状態・門・イベント

記号: U=unset、O=offline、M=match、X=mismatch、L=legacy。`g` は新状態の門入力。
`C(g)`=元 OBSConnected、`M(g)`=元 SceneMapChanged、`S(g)`=ScenesConfigured、`D`=元 OBSDisconnected。
設定由来 S は現在のシーン設定・全カメラを伴う。接続・地図に追加の S はない。

| 行 | 入口 × 前の状態 / 条件 | 次の状態 | 門入力 | Machine に送るイベント |
|---|---|---|---|---|
| CC-T01 | 起動 / 対象空 | U | none | S(none)、HiddenRestored |
| CC-T02 | 起動 / 対象あり | O | none | S(none)、HiddenRestored |
| CC-T03 | 接続 × 全状態 / Legacy=true | L | open | C(open) |
| CC-T04 | 通常接続 × 全状態 / 対象空 | U | closed | C(closed) |
| CC-T05 | 通常接続 × 全状態 / 対象=現在名 | M | open | C(open) |
| CC-T06 | 通常接続 × 全状態 / 対象≠現在名 | X | closed | C(closed) |
| CC-T07 | 切断・Changing × M/X/O / 対象あり | O | none | D（門を閉じない） |
| CC-T08 | 切断・Changing × U / 対象空 | U | none | D |
| CC-T09 | 切断 × L / 対象空・あり | U / O | none | D。legacy 印を無効化 |
| CC-T10 | Changed / 読み直し完了まで | U / O のまま | none | なし。その後の C は T03〜06 |
| CC-T11 | 地図更新 × U / 対象空 | U | closed | M(closed) |
| CC-T12 | 地図更新 × M/X / 現在名が対象と一致 | M | open | M(open) |
| CC-T13 | 地図更新 × M/X / 現在名が対象と不一致 | X | closed | M(closed) |
| CC-T14 | 地図更新 × L | L | open | M(open)。Collection は判定しない |
| CC-T15 | 地図更新・項目イベント × 未接続 U/O | そのまま | none | prepareMap で破棄 |
| CC-T16 | 対象保存 × 通常接続 U/M/X / 新対象空 | U | closed | S(closed) |
| CC-T17 | 対象保存 × 通常接続 U/M/X / 新対象=現在名 | M | open | S(open) |
| CC-T18 | 対象保存 × 通常接続 U/M/X / 新対象≠現在名 | X | closed | S(closed) |
| CC-T19 | 対象保存 × 未接続 U/O / 新対象空・あり | U / O | none | Scenes/カメラ入力があれば S(none)。対象だけなら送らない |
| CC-T20 | 対象保存 × L / 新対象空・あり | L | open | Scenes/カメラ入力があれば S(open)。対象だけなら送らない。控えの門は不変 |
| CC-T21 | 対象以外の設定・カメラ保存 × 全状態 | 同じ判定結果 | g | S(g)。URL だけで門同値なら送らない |
| CC-T22 | 配信開始・停止・Tick・カメラ入力 × 全状態 | そのまま | 追加なし | 元イベントだけ。配信値は更新、門の再判断イベントは足さない |
| CC-T23 | 通常接続で現在名不明 / 対象あり・空 | X / U | closed | C(closed)。名前不明の X は unknown 注意、U は未指定注意 |
| CC-T24 | 接続中の空 Collection の地図 / 対象あり | X | closed | M(closed)。nil 地図は既存どおり破棄 |

T16〜18 は Scenes/カメラ入力または控えに対する門変更があるときだけ表の S を1回送る。対象だけで同値門なら送らない。
T12/13 はコレクション名だけ変わる場合を含む。地図のシーン・項目が同じでも判定を省かない。

### 不変条件

| # | 守ること |
|---|---|
| CC-I01 | 古い OBS の優先は対象が空でも崩さない。Legacy の判定元は現在の接続イベントだけ |
| CC-I02 | 未接続中に対象を空→元へ戻しても控えの門・持ち主・戻り先を変えない（シーン設定自体は同じという前提） |
| CC-I03 | 対象文字列だけの変更は ConfigEpoch の理由にしない。閉門による GateEpoch・所有権の整理は Machine に一任 |
| CC-I04 | 新地図/設定と新門を同時に渡す。1入力で閉開の作用・判断は1回 |
| CC-I05 | status・HTTP の文・窓は同じ確定した Snapshot の値を使う。publish/Render は Machine を進めない |
| CC-I06 | 一致に戻っても旧所有権を復元せず、配信開始時切替を遅れて出さない（SI-4 の契約）。切替途中は門 none の切断として扱う |
| CC-I07 | SI-5 の判定結果を SI-6/7 が使える形にするが、この作業で requestWatch/SelectScene/URL の送信抑止や API の断りを実装しない |

## 7. 試験の列（実装時）

| 行名 | 入力の列 | 確かめる結果 / 対応 |
|---|---|---|
| CC-SQ01 StartupUnset | OBS停止・対象空で New → 通常 OBS 起動/接続 | 初期 U/none/未指定注意 → U/closed。C の時点から門付き。T01/04 |
| CC-SQ02 StartupMatch | 対象C1、OBS起動済みC1で本体起動 | O/none → M/open、注意なし、JSON現在名C1。T02/05 |
| CC-SQ03 StartupMismatch | 対象C1、OBS起動済みC2で本体起動 | O→X/closed、最初の C でバッチなし、両名入り注意。T06 |
| CC-SQ04 OBSStart | 本体起動・対象C1、OBS停止 → C1起動 / C2起動（別ケース） | O→M / X。同じ注意が HTTP と窓に出る。T05/06 |
| CC-SQ05 SwitchCollection | M(C1) → Changing → Changed → C2接続 → C1へ戻る | M→O→X→O→M。core 単体（internal/core/collection_test.go）で D→C を入力。途中はDだけ・none、現在名空、追加Sなし。T07/10/06/05 |
| CC-SQ06 ChangedOnly | M → ChangingなしのChanged → 読み直し | 偽の OBS の結合（internal/core/integration_collection_test.go）で Changed だけを発生させ、obs の beginSwitch による D→C の順を確認。名前を先取りせず、切替中 O。T07/10 |
| CC-SQ07 SaveTarget | 接続C1で空→C1→C2→空→C1。対象だけ（Scenes/Cameras=nil） | 初期U/closedから、空→C1: S(open)、C1→C2: S(closed)、C2→空: Sなし（closed保持）、空→C1: S(open)。observe の門・送出数とバッチで確認。Machine の世代値は GT-SQ-11 を参照。T16〜18 |
| CC-SQ08 StreamingSwitch | 配信中M → C2へ切替 → C1へ戻す。別ケースで配信中に対象保存 | Streaming維持、X注意、復帰開門でStartSceneなし。T05〜07/16〜18/22。送信全経路の試験はSI-6 |
| CC-SQ09 RenameCollection | 接続C1で名前だけC2に変更 → 30秒読み直し → C1へ戻す / 設定をC2へ（別ケース） | 切断なしM→X→M、M(g)だけ（設定保存の場合はS）、今の地図で1回だけ判断。T12/13/17 |
| CC-SQ10 LegacyPriority | 対象空・ありの両方で古いOBSに接続、対象保存、切断、通常OBS再接続 | L/open優先、現在名空、未指定/不一致文なし、既存legacy注意あり、シーンの名前の注意も今のまま出る。切断はU/O。T03/09/14/20 |
| CC-SQ11 OfflineRoundTrip | 自動待機/手動待機それぞれでM→切断→対象空→元C1→同一情報で再接続 | Uを経てO、対象だけなのでSなし、控えの門と見える持ち主/戻り先を保持、余分なバッチなし。世代値は GT-SQ-10・11 を参照。T19/05、switcher GT-SQ-10 |
| CC-SQ12 OfflineKeepChanged | 切断中に対象空のまま / C2へ変えたままで通常C1へ接続 | 接続までnone、接続で初めてU/Xのclosedを渡す。T04/06/19 |
| CC-SQ13 StatusShape | 5状態、未接続unset、接続中unset、legacy対象空をmarshal(Render(ja/en)) | obsの3キーが各1回・常にstring、null/省略なし、未知は空、大小/前後空白/日本語を維持。既存キー・warnings=[]も保持 |
| CC-SQ14 WarningFilter | U/Xと、切断後に控えclosedのOにシーン名注意2系統・ソース注意・他の注意を混在 → Mへ | 対象コードが消え、U/Xではコレクション文が先頭、Oではコレクション文なし、他注意維持、Mでシーン・ソース注意再表示。元配列不変。CC-D06 |
| CC-SQ15 WindowRender | unset/mismatch＋パスワード未設定/反映中/失敗/MediaMTX注意、ja/en、長い名前 | コレクション文は最後まで最上段・1回、HTTPの文に窓のsafe・改行変換を通した値と同じ（scheme://…を含む名前も検証）、共有Msg不変。折り返し/窓高さ確認 |
| CC-SQ16 InputOrder | 地図だけ/対象だけで閉開、同値地図・同値設定、旧門closed→Legacy接続 | observeで接続・地図は元イベント1回だけ、対象保存は§2の条件でSが0/1回と検査。新地図より先に開門しない。T03/12/13/16〜18 |
| CC-SQ17 UnknownAndStale | 通常Cのnil/空Collection、空シーンでもCollectionあり、切断後の古い地図・項目入力 | CC-D07のclosed/unknownまたは未指定注意、空シーンはknown、切断後入力破棄。T15/23/24 |
| CC-SQ18 AppWiring | coreDepsとapplyLive、対象だけの保存、空文字ポインタの複製 | 対象が届く、空とnilの区別、Scenesの差分省略を維持。SI-7用の現在名がSnapshotに出る |
| CC-SQ19 CombinedSave | 1回の保存でシーン設定と対象を同時変更 | Sがちょうど1回、新しい設定と門が同時に届き、旧門での判断なし。CC-I04 |
| CC-SQ20 InitialGate | New → S(none) → D、別ケースでC(closed)→D→Scenesを明示したS(none) | coreの控えは初期open（Machineの初期値と一致）でnone/Dでは変わらず、closed送出後はclosedを保持 |

共通 fixture（core・app・偽の OBS）は、対象と地図の Collection を同じ値（testCollection）にそろえる。未指定・不一致を試す行だけ明示的に変える。判定を緩めて既存試験を通さない。

実装時の検証先: core の状態/イベント列は `internal/core/collection_test.go`、app は既存 wiring/settings 試験、窓は `internal/gui`、文は i18n の一覧試験。
実装後の基本コマンド案: `go test ./internal/core ./internal/app ./internal/gui ./internal/i18n`。
本設計作業では試験を追加・実行しない。SI-7 の ClassifyChanges 配線は known/unknown（unset接続中も含む）の別試験で検証する。

## 8. spec との整合とほかの task への申し送り

- Q1 は決定済み: 対象あり・接続中・現在名不明は mismatch/closed と unknown 注意、対象なしは unset。spec v1.04 §4.1 に反映済み。
- Q2 は決定済み: 接続・地図に S を重ねない。spec v1.04 §4.3 と一致。
- 地図由来のソース注意も抑止する決定は spec v1.04 §4.4 と一致。具体的な code は §5。
- SI-7 は §4 の WithOBSCollection 配線と試験を SI-8 より前に入れる。SettingsTransaction を触るのは SI-7 だけ。
- SI-8 は collection が空なら「設定のコレクションを今の名前に変える」を出さない。
- SI-6 の外の門・開門合図、SI-7 の断り、SI-10 のベル永続化、SI-16 の全 Scenes と無効時開始シーン名の列は各 task に残す。SI-6/7 は未接続中の制御可否を Machine の門の控えだけから決めず、core の表示状態を使う。

## 変更履歴

| 日付 | 版 | 変更 |
|---|---|---|
| 2026-12-10 | v0.2 | Fable レビュー Important 5 / Minor 5 と指揮者の決定を反映。core の門の控え、単一の送出条件、注意の抑止・unknown 文、試験の列、SI-7/8/16 の境界を明確化。spec v1.04 と現行コードを照合 |
