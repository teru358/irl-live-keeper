# switcher「入口 × 状態」の差分表 — SI-15 結び付きと UUID での比べ

- 版: v0.2（2026-12-10）。設計案。製品コード・試験の変更、commit は含めない。
- 正: [scene identity spec](../specs/2026-12-09-scene-identity-design.md) v1.03 §0・§5.1・§5.3・§5.4・§8・§9。
- 範囲: [task 表](2026-12-10-scene-identity-tasks.md) SI-15。記録からの結び付き生成は SI-14、core の添付・変換は SI-16。
- 基準: [門の表](2026-12-10-switcher-table-gate.md) v0.2 と現行 `internal/switcher/`。本文にない行は今のまま。
- 新規行は SB-、試験の列は SB-SQ-、不変条件は SB-INV-。T はすべて SW。

## 0. 決めた細部（spec に明記のない部分の案）

| # | 決めること | 案と理由 |
|---|---|---|
| D-01 | 添付の有無と空 | 3イベントに `SceneBindings *SceneBindings`。nil は「渡さない＝前のを保つ」、非nilの空の値は「全部消して空へ置換」。core は毎回非nilの全量を添える。古い OBS・対象変更で消す場合も空を明示する |
| D-02 | 所有と同値 | 受信時に2つの map を複製。内部のnil mapと空mapは内容同値。順序は比較しない。未受信と明示的な空は解決結果が同じなので受信済みフラグは不要 |
| D-03 | 変更の単位 | `Bindings` と `Unresolvable` のどちらかの内容が違えば BΔ。未受信→空は BΔ にしない。表だけの変更では新たな世代を導入しない |
| D-04 | 矛盾した入力 | 同じ名前が両方にあれば Unresolvable が勝つ。空の UUID は不明。空名は実解決・比較用UUIDとも不明（名前比較では空名どうしの一致は可）。2つの名前が同じ UUID に結び付く入力は core が作らない前提で、Machine は検査しない |
| D-05 | 地図にない結び付き | 実解決は、結び付きの UUID が地図にない場合も最後の名前検索へ進む。core は名前で別UUIDを引かせたくない名前を必ず Unresolvable にする（§5.3）。比較専用の引き方では地図の有無を問わない |
| D-06 | 門との順 | 旧設定の比較材料を確保→結び付き→地図/設定・観測の取り込み→門の共通手続き→入口固有の解除・整理・判断。門変化時は共通手続きだけが整理・判断する |
| D-07 | 待機先の未知UUID | 有効な行を名前の scene が同じなら先勝ちで正規化（現行互換）。各側の組を集合化し、旧新の組を§4の比較で一対一対応できるかで比べる。部分的に不明な組も全一覧の名前比較には戻さない |
| D-08 | 無効の開始時の名前 | Machine の `StartScene *string` は現行どおり nil=切替無効。無効時の名前は SI-16 の core の別項目と記録が保持する。Machine は無効時に実行用の名前を持たず、有効な全名前を置換する（§1・§4） |
| D-09 | 無効な地図入力 | 未接続または Map=nil の SceneMapChanged は結び付きも含め従来どおり無視。切断中の更新は ScenesConfigured を使う契約。OBSConnected の Map=nil は従来どおり空地図にする |

この節は実装案であり、spec の追加要件として確定したものではない。

## 1. 型の差分と記号

```go
// internal/switcher の公開入力型。core 側の型の alias にしない。
type SceneBindings struct {
    Bindings     map[string]string   // 設定の名前 → UUID、全量
    Unresolvable map[string]struct{} // 名前の集合、全量
}
// OBSConnected / SceneMapChanged / ScenesConfigured にそれぞれ追加:
// SceneBindings *SceneBindings
// state に追加:
// SceneBindings SceneBindings // Machine が所有する写し。初期値は空
```

`switcher` は `internal/sceneids`（SI-14 の純粋な記録・解決）を import しない。
core が `sceneids` の結果から `switcher.SceneBindings` を組み立て、両方を知る。
SI-14 の実体は本設計時の作業木にはまだなく、型の別名や直接依存を前提にしない。
`Batch`・`PendingBatch`・`Snapshot` に表を追加しない。表は設定の名前を引くためで、履歴・Action・期待のUUIDは置換しない。
`StandbyUUID`・`StartSceneUUID` は従来どおり実解決のキャッシュ。待機先の解決済み表は状態に増やさない。

| 記号 | 意味 |
|---|---|
| E / C / G↓ / G↑ / Jg / X / Q / P | 門の表と同じ。E=expire、C=clearOwner、Jg=門を加味したjb、X/Q=シーン/項目の期待、P=Pending |
| A / D / S | 現在の監視 / 別の監視または逃がし先 / 共通待機の UUID（門の表と同じ） |
| B / BΔ | 結び付きの全量取り込み / その内容が変化したこと。nil添付ならBは何もしない |
| F / R | refine / resplit→reconcile(at)→refine。Fは最新の結び付きで実解決する |
| I= / I≠ | 設定の意味が同じ / 違う（§4）。同じ名前でも旧新の既知UUIDが違えば I≠ |

各セルは E 後の変化。[] はバッチなし。各状態列は独立した観点として合わせて読む。省略した世代は不変。

## 2. 取り込む手続きと早戻り・門との順

実装案: `applySceneBindings(b *SceneBindings) bool` は同値判定・複製・置換だけを行い、C/F/判断をしない。
非nilなら内容同値でも丸ごとコピーする。`sameMap` は地図だけ、`sameConfig` は設定の意味だけを比べ、門を混ぜない。
BΔ は `sameConfig` の結果と独立。ただし ScenesConfigured が既知のUUIDを替えれば、§4の比較の結果は I≠ になる。

| 入口 | 旧値で確保→取り込み | 門の共通手続きと、その後 |
|---|---|---|
| `onConnected` | PrevConn* と配信差分を確保→B→地図・Connected/Streaming/Scene/Transition/Studio/HiddenRestoredDoneを現行どおり取り込み。配信差分の StreamEpoch と UserShown の処理も1回だけ行う | `applyCollectionGate`。変化ならその結果だけ返す。非変化なら現行の PrevConn* 比較でC、`StandbyUUID=PrevConnStandby`→R→Jg。新しい表を持ってから新地図に替える |
| `onMapChanged` | D-09の無効入力を除く→旧地図でsameMapとRetained再照合要否を確保→B→新地図をコピー | **sameMap早戻り前**に門の手続き。変化ならその結果だけ。非変化かつ地図同値・再照合不要・BΔなしなら早戻り。地図が違う、またはRetained再照合が必要ならR→Jg。地図同値・再照合不要でBΔだけならF→Jg（resplit/reconcileは通さない） |
| `onConfigured` | 旧名を旧表で引いた比較材料と待機・開始時のシーンの旧名を全て確保→B→新名を新表で引き I=/I≠ と待機変更を算出→名前を全てコピー。I≠なら設定・カメラ状態の整理とConfigEpoch++を現行どおり取り込む | **sameConfig早戻り前**に門の手続き。変化ならその結果だけ。非変化なら§4のC条件を適用。I=かつBΔなし、かつ待機と開始時のシーンの名前が前と同じなら早戻り（開始時はnil/non-nilも比較。名前の置換は済ませる）。それ以外はF→Jg |

門の手続きは門の表 §2 の G↓/G↑ の順を保つ。最新の設定・表・地図を使うため、Bをその後へ移さない。
門が変化した場合に呼び元でFやJgを重ねない。G↓なら必ずC、G↑なら以前の持ち主を復元しない。
I≠と門変化が同時ならConfigEpochも更新し、閉じる場合はGateEpochも進める（独立した理由）。
門非変化かつclosedでもFは実行し、Jgの出力だけを止める。地図も設定も同じでBΔまたは門変化なら必ずF→判断へ至る。
`ScenesConfigured` は同値でも待機・開始時のシーン・待機先の全行と並びを替える。現行の同値分岐の「Fallbacksだけコピー」は拡張する。

## 3. 実際に引く順と、その場で引き直す所

共通の純粋な解決関数（実装案 `resolveScene(map, name, bindings) string`）を `resolve` と `ResolveFallbacks` で共有する。

1. 名前が空・地図なしなら引けない。Unresolvable にあれば必ず引けない。
2. Bindings[name] が空でなく、地図の Scenes にそのUUIDがあれば返す。地図の今の名前は一致しなくてよい。
3. その他は現行の名前検索（完全一致、trimしない、重複ならUUIDの辞書順で先）。

`ResolveFallbacks(m *scenemap.Map, standbyName string, rows []FallbackRow, b SceneBindings) Resolved` とする案。
待機・各行のscene/fallbackに同じ関数を使い、既存の警告・先勝ち・待機は終端の規則は保つ。
地図nilなら `Known=false`・警告なし、取得済み空地図なら `Known=true`。結び付きだけで存在を推定しない。
Unresolvableは名前で引けないものとして警告し、行は現行どおり適用しない。Machineで記録の修復や改名候補の検証はしない。

| 引き直す所（現行呼び出しの全箇所） | 差分 |
|---|---|
| `geometry.go: resolve` | 共通関数へ最新のstate.SceneBindingsを渡す |
| `fallback.go: ResolveFallbacks` 内の待機・全行の両端 | ローカルbyNameを共通関数へ。Bindings/Unresolvableを全て適用 |
| `machine.go: refine` | 待機・有効なStartSceneを `resolve`。同UUIDの改名なら従来のUUID変更によるCに入らない |
| `machine.go: resolved()` | 毎回stateの表をResolveFallbacksへ渡す。古い結び付きでの解決をキャッシュしない |
| `machine.go: decide` → `resolved()` | 自動の退避先探索を新しい表で行う |
| `manual.go: offPlan` → `resolved()` | 手動OFFの退避先探索も同じ表 |
| `machine.go: Snapshot` → `resolved().Warnings` | 警告の名前と行番号は最新の設定を使う（地図があるときだけ） |

`Approve` の自動・手動OFFの再判断（`purposeValid`→`decide`/`offPlan`）も上記経由で最新の表を使う。
`approve.go: purposeValid` の `PurposeStartScene` は現行の配信中条件に `(!isSet || target == s.StartSceneUUID)` を追加し、最新のFの実解決と固定済みの切替先を比較する。古い切替先を新しいUUIDへ書き換えず却下する。
`classOf` は F が更新した StandbyUUID を使う。`nameInMap`/`sceneLabel` はUUIDの表示名を得る処理なので変えない。
`Scene`・ReturnScene・Stack/Rest/Last・X/PのUUIDを名前で引き直す処理は追加しない。

## 4. onConfigured の比較と renamed

比較専用 `bindingUUID(name, b) (uuid, known)` は地図を参照しない。
Unresolvable・空名・未登録・空UUIDならknown=false。それ以外は地図に未存在でもknown=true。
必ず**旧設定の全項目を旧表で先に引いて値として保持**し、その後Bで置換、新設定を新表で引く。
`resolved()`・StandbyUUID・StartSceneUUIDを比較に使わない（切断時に空になり、待機先はその場で引くため）。

| 比較項目 | 同値の決め方 |
|---|---|
| 1つの名前 | 両側knownならUUIDの一致。どちらかunknownなら旧名==新名。未知のUUIDの空文字どうしを根拠に一致させない |
| 待機 | 上の比較。その否定を `standbyChanged` とし、名前差だけを見る `renamed` を置き換える |
| 開始時のシーン | nil/non-nil（切替の有効・無効）が一致すること。両方非nilなら上の比較。両方nilは無効として同値（coreで保持する無効時の名前は比較対象外） |
| 待機先の一覧 | （scene UUID→fallback UUID）の組の集合。行順を無視する。未知の端点だけその端点の名前で比べる（sceneが既知でfallbackだけ未知でもsceneはUUIDで比べる）。両端が合う組の一対一対応を求め、貪欲な先着対応で決めない |
| その他 | 初回 `ConfigEpoch==0` は必ず非同値。AutoEnabled、正規化したStudioModeHide（空=standby）、Camerasの内容と並びの現行比較を残す |

I=なら名前を全て替えてConfigEpochは進めず、名前差を理由とするCをしない。
I≠ならConfigEpoch++。待機の `standbyChanged` ならauto/manualともC、またautoかつAutoEnabled=falseならC。
待機以外だけの実変更で一律にCを増やさない。カメラ状態の保持/追加DOWN/削除と関連する項目印の整理は今のまま。
その後のFでは、接続中の待機の実解決UUIDの変更・消失など従来の解除条件も働く。
したがって「同UUIDなら持ち主保持」は他の設定変更・門・シーン差分による解除まで抑止する意味ではない。
X/Q/Pは設定イベントで一括削除しない。I=なら同じ世代、I≠なら旧世代のPは既存のApproveで却下する。
表だけが地図イベントで変わるとConfigEpochは進まないが、承認時の目的再検査は最新の解決を使う。StartSceneも§3の切替先比較を追加し、古い切替先を承認しない。

## 5. 切断の間

`onDisconnected` は表を捨てない。門も変えず、owner・戻り先・履歴を保つ。
現行どおりConnEpoch++、PrevConn*を保存し、Map・StandbyUUID・StartSceneUUID・X/Qを消し、Pは残す。
切断中のScenesConfiguredはcoreが記録から全量を添える（記録名と設定値が同じ項目だけ結ぶ。記録なし・値違いは未登録でありUnresolvableにしない）。
旧表と新表による比較なら、改名結果はI=、その後の別シーンの保存は未知側の名前比較でI≠と判定できる。
Fは接続なしなら解決UUIDを空にして所有権整理前に戻る現行の形を保ち、Jgもバッチなし。結び付きだけでシーンを実解決しない。
再接続は新しい表→新地図の順で取り込み、PrevConnStandbyと新しい実解決結果を比べる。UUIDが同じ改名だけならCにならない。
切断中に実際に待機設定を変えた場合の `standbyChanged` によるCは残す。切断を理由とする無条件の保持ではない。

## 6. 入口 × 状態（差分）

| # / 入口・条件 | 持ち主なし | 自動 | 手動 | 待機先にいる | 期待あり | 未完了バッチあり |
|---|---|---|---|---|---|---|
| SB-CN-01 OBSConnected〔門同値/none〕 | B→R→Jg | 同UUID改名ならK/L保持。PrevConn差分ならC | 同UUID改名ならR/H保持。差分ならC | PrevConnStandbyから新表でF。今のSceneは不変 | 接続でXを再建しない | P保持。切断をまたぐ旧PはConnEpoch不一致 |
| SB-CN-02 OBSConnected〔門変化〕 | B→受信値→G↓/G↑ | 門の表どおりC済み/復元なし | 同左 | 最新表と地図で整理 | G↓でX消去、Qは門の表どおり | P保持、閉じる場合だけGateEpoch+1 |
| SB-MP-01 SceneMapChanged〔地図差分・Retained再照合またはBΔ、門非変化〕 | B→地図差分/再照合ありならR→Jg、同地図でBΔだけならF→Jg | 同UUIDならK/L保持。待機UUID変更ならFでC | 同UUIDならR/H保持。変更ならFでC | Scene不変、新しい経路で判断 | 同UUID改名ならX保持、Fの解除時は作用無効 | P保持、ConfigEpoch不変。最新表で承認再検査 |
| SB-MP-02 SceneMapChanged〔地図同値、再照合不要、BΔなし、門非変化〕 | B→早戻り | 同左 | 同左 | Retained再照合が必要な入力はSB-MP-01 | 今のまま | 世代不変 |
| SB-MP-03 SceneMapChanged〔門変化〕 | B→地図→G↓/G↑ | 門の表どおり | 同左 | 地図同値でも実行 | G↓でX消去 | P保持、門の表どおり |
| SB-CF-01 ScenesConfigured〔I=、門非変化〕 | B→全名置換、BΔまたは待機/開始時の名前変更ならF→Jg | 名前差によるCなし、K/L保持 | 名前差によるCなし、R/H保持 | 設定の新名・順へ置換、Scene不変 | X/Q保持（Eによる期限切れは別） | P保持、ConfigEpoch不変。BΔなし、かつ待機/開始時の名前が前と同じなら判断を省略 |
| SB-CF-02 ScenesConfigured〔I≠、門非変化〕 | B→全設定→F→Jg | 待機変更/auto無効ならC、ほかはF | 待機変更ならC、ほかはF | 設定だけではSceneEpochを進めない | X/Qを一括削除しない | P保持、ConfigEpoch+1、旧設定世代は却下 |
| SB-CF-03 ScenesConfigured〔門変化〕 | 比較→B→全名/設定→G↓/G↑ | 門の表どおり | 同左 | I=でも門処理 | G↓でX消去 | I≠だけConfigEpoch+1、閉じる場合だけGateEpoch+1 |
| SB-DC-01 OBSDisconnected | 表を保持、[] | owner/K/L保持 | owner/R/H保持 | Scene保持、実解決UUID消去 | X/Q消去（現行） | P保持、ConnEpoch+1、門・GateEpoch不変 |
| SB-DC-02 切断中ScenesConfigured〔同UUID改名〕 | 旧表で比較→B→全名置換、[] | K/L保持 | R/H保持 | Mapなし、実解決なし | 再建しない | ConfigEpoch不変、P保持 |
| SB-DC-03 切断中ScenesConfigured〔その後別シーンを選択〕 | 未知側は名前比較→I≠、[] | 待機変更ならC | 待機変更ならC | 地図での推測なし | 再建しない | ConfigEpoch+1、P保持 |

K/R/H/Lは0cどおりStack/ReturnScene/Rest/Last。閉中のJgは[]。
SB-CF-01も実解決UUIDが変わるBΔならFのC条件は働く。Unresolvable追加で待機が引けなくなる場合を含む。
他の入口は既存のF・`resolved()`経由で最新表を使う。別の改名イベントや表だけのイベントは作らない。

## 7. 不変条件

| # | INV |
|---|---|
| SB-INV-01 | 表は全量で置換・所有する。入力mapの後からの変更でMachineの状態は変わらない。nil添付と非nil空は区別する |
| SB-INV-02 | 3入口で早戻り・門の整理判断より先に表を取り込む。ただし設定比較の旧UUIDは置換より先に確保する |
| SB-INV-03 | UnresolvableはBindings・名前検索の両方より優先。実解決は地図の存在を要し、比較専用は地図を使わない |
| SB-INV-04 | 改名だけで同じUUIDならConfigEpoch・owner/K/R/H/L・X/Pを変えない。設定イベントでは全名前と行順を最新にする |
| SB-INV-05 | 未知UUIDの空どうしでは同値にしない。名前へ戻すのは未知を含む項目/端点だけ |
| SB-INV-06 | 切断は表を捨てない。切断中も改名と別シーンへの変更を区別する。実解決・判断は地図の復帰を待つ |
| SB-INV-07 | 表だけの変更で世代を進めない。ScenesConfiguredの既知UUID変更は実設定変更としてConfigEpochを進める |
| SB-INV-08 | 門の表の停止・世代・履歴保持規則を守る。整理判断は入口と門の共通手続きで二重実行しない |

## 8. 試験の列（実装役用、試験コードはこの作業では書かない）

共通fixture: 接続・配信中、auto有効、A→D→S、地図と旧表を用意。各行独立。X/Pは期限内にし、世代・owner/K/R/H/L・ActionのUUID・警告も検査する。
§9「Machineへの渡し方」の5項目を SQ-01〜06 に、切断中の2項目を SQ-07/08 に対応させる。

| # | spec §9 対応 / 入力の列 | 期待する検査 |
|---|---|---|
| SB-SQ-01 | Machine①: autoでSにいる/autoでDにいる/manualでSにいる、を個別に。旧待機名/待機先のscene/fallbackをOBSで改名→SceneMapChangedに旧名→同UUIDの表→書けたScenesConfiguredに新名→同UUIDの表 | 書く前後ともowner/K/R/H/L・ConfigEpoch不変、X/P保持。旧名で別UUIDの「待機」を追加してもそちらへのActionなし。必要なTick/Approveでも同じUUIDを使う |
| SB-SQ-01a | SQ-01の改名後の地図と書けた設定の間に、古い名前のまま・同じ表で、設定がまったく同じScenesConfiguredを挟む | I=、BΔなしで早戻り。ConfigEpoch・owner/K/R/H/L・X/P保持 |
| SB-SQ-01b | SQ-01の同じ位置に、古い名前のまま・同じ表でカメラだけ変えたScenesConfiguredを挟む（01aと独立） | I≠でConfigEpoch+1、旧Pは却下。待機は同じUUIDなのでCなし、owner/K/R/H/L保持。書けた設定も変更後のカメラを保つ |
| SB-SQ-02 | Machine②: 名前で別UUIDに引ける地図で、Unresolvableを設定。Bindingsにも同名を入れた場合を含む。resolveと待機先の両端で実施 | 引けない。警告あり、別UUIDの経路/Actionなし。Snapshot・自動・手動OFF・承認の再判断にも適用 |
| SB-SQ-02a | StreamStartedでStartSceneのSetSceneバッチを作成→承認前にsameMapのSceneMapChangedでその名前をUnresolvableにする/別UUIDへ結び直す（各々実施）。門非変化、ConfigEpoch不変 | FでStartSceneUUIDが空/別UUIDになる。PurposeStartSceneは配信中でも `!isSet \|\| target == s.StartSceneUUID` を満たさずReject、古いUUIDへのActionなし。変更なしならProceed |
| SB-SQ-03 | Machine③: 同名が2つのUUIDで存在し、辞書順で後のUUIDをBindingsに指定 | resolve/ResolveFallbacksとも指定UUID。表なし/空なら辞書順の従来動作、地図にない結び付きはD-05、地図nilならKnown=false |
| SB-SQ-04 | Machine④: 地図と設定の名前は同じ→ScenesConfiguredでBindingsだけ変更/Unresolvableだけ追加/解除。SceneMapChangedのsameMap経路も個別実施 | 新表が当たってF→Jg。既知UUID変更の設定はConfigEpoch+1、地図入口では不変。実待機UUID変更ならC。解除後も古い表に戻らない。sameMap・Retained再照合不要・門非変化でBΔだけの場合はF→Jgのみで、Hiddenの記録とHiddenRevisionが変わらない（Eや判断でも項目を変えないfixture） |
| SB-SQ-05 | Machine⑤前半: 待機/開始時/待機先の各名前を同UUIDの別名へ一括置換。行の並べ替え、scene名の入れ替え・玉突き、同じfallbackを含める | I=、全名・行順が更新されConfigEpoch不変、名前によるCなし。旧名を新表で先に引く実装なら失敗するfixtureを使う |
| SB-SQ-06 | Machine⑤後半: 名前が同じで既知UUID変更/名前とUUID両方変更/未知側で名前変更を各項目に。AutoEnabled・StartScene nil切替・StudioModeHide・Cameras内容/順も個別変更 | I≠でConfigEpoch+1、待機変更はC、旧PはApproveでReject。他項目の比較を省かない。片側未知でも名前同一なら従来どおり同値。待機先は片端未知と並べ替えを併用して検査 |
| SB-SQ-07 | 改名の書き込み・切断①: ownerとX/Pあり→OBSDisconnected→記録から作った新名→同UUIDの表を添えScenesConfigured（門none） | 切断でConnEpoch+1・X/Q消去・P保持、表保持。その後の改名でConfigEpoch不変、owner/K/R/H/L保持、Map/解決UUIDは空、出力なし |
| SB-SQ-08 | 同・切断②: SQ-07の直後→人が別の待機名を選ぶScenesConfigured。新名は記録と不一致なので新表にない（Unresolvableにもない） | 空UUIDどうしで同値にせずConfigEpoch+1、待機変更なのでC、出力なし。待機先/開始時の別名変更でも世代が進む。旧表も未受信の場合を追加 |
| SB-SQ-08a | SQ-07の直後、待機を、ほかの項目の記録（待機先のfallback側または開始時のシーン）で新表にある名前へ替える。両側既知でUUIDは別。待機先のscene側の名前は使わない | UUID比較でI≠、ConfigEpoch+1、待機変更なのでC、出力なし。新名が表にないSQ-08と両方を検査 |
| SB-SQ-09 | 3入口それぞれでBΔとG↓/G↑を同時入力。sameMap/sameConfigになる場合も実施 | 最新の表・地図・名前でF、整理判断1回、G↓は[]/C、G↑は最新状態から判断。GateEpochとConfigEpochは独立、StartSceneの後追いなし |
| SB-SQ-10 | 全入口で内容のある旧表から、nil添付→非nil空→内容同値の全量（空）を段階ごとに入力。地図/設定同値、門非変化、Retained再照合不要。受けた後に入力の2つのmapを書き換える | 各段の期待は以下。入力の変更は状態へ漏れない。無効Map入力はD-09どおり |
| SB-SQ-10a | nil添付 | 前の表を保持、BΔなし。Map/Configuredは早戻り、Connectedは通常の再接続判断 |
| SB-SQ-10b | 非nil空へ置換 | 両表を消してBΔ。Map/ConfiguredはF→Jg。名前検索へ落ちて待機が別UUIDになればC。Connectedは空の新表で通常の再接続判断 |
| SB-SQ-10c | 内容同値の全量を再添付（非空の同値全量も別途実施） | BΔなし。Map/Configuredは早戻り、Connectedは通常の再接続判断。内容同値でも入力mapを複製する |
| SB-SQ-11 | SQ-07のあと同じScene/Streaming/CollectionでOBSConnected、改名後も同UUID。別途、待機を作り直して別UUIDで再接続 | 前者はPrevConnStandbyとの比較でowner保持、後者はFでC。切断中保持した表を、新接続の全量表で置換してから判断する |
| SB-SQ-11a | 書く前の改名で再接続: 待機A→u1でownerあり→切断→OBSConnected{地図: u1の名前はB、別UUIDの新しいAもある、表: A→u1}。設定はAのまま、Scene/Streaming/Collectionは切断前と同じ、門非変化 | 待機はu1、PrevConnStandby=u1と一致してowner/K/R/H/L保持。新しいAへのActionなし |
| SB-SQ-11b | 取り込み順の検査: 切断中の表はA→u1、PrevConnStandby=u1。OBSConnectedの新表ではAをUnresolvableにする。地図にはu1と、名前Aの別シーンがある。ほかの再接続条件は11aと同じ | 新表を先に取り込むので待機は引けず、PrevConnStandbyとの差分でC、警告あり、名前AへのActionなし。古い表で先にrefineしてu1を引きownerを残す実装は失敗する |

## 9. spec への質問

明白な食い違いは現時点ではない。D-05は§5.4の「Bindingsで地図にあるUUID→名前」の順の具体化、D-08は無効時の名前をcoreに別途運ぶ§5.5との境界の案。
なおtask表のSI-4の「OBSConnectedの形を変えるのはこのtaskだけ」は、§5.4とSI-15の添付追加を含めると字面上競合する。本表では門/LegacyをSI-4、SceneBindings追加をSI-15と読む（task表の担当範囲の表現を後で揃える）。

## 10. 変更履歴

| 日付 | 版 | 変更 |
|---|---|---|
| 2026-12-10 | v0.2 | Fableレビュー（Important 1 / Minor 4）を反映。再接続の取り込み順、StartSceneの承認再検査、早戻りの名前条件、保存・選び直し・全量置換の試験列、同地図でのF/Rの分岐を補強し、現行spec v1.03と照合した |
