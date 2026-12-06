# ソースのサンプル

OBS のブラウザソースに重ねる「ソース」のサンプルです。背景は透明（「ビットレート（カメラ1）」だけ半透明の黒）で、字には影を付けてあります。画像は使っていません。

## 使い方

1. 管理ページの「ソース」を開き、「新しく作る」を押す
2. 「表示名」に、各サンプルの「表示名の例」を入れる（好きな名前でかまいません）
3. 「HTML 本文」を空にして、サンプルの HTML（下の ```html の枠の中身）を貼る。プレビューと「回線の状況のテスト」で、見え方を確かめられる
4. 「OBS 用 URL と大きさ」を開き、「おすすめの幅」と「おすすめの高さ」に、サンプルの「OBS のおすすめの大きさ」の値を入れる（入れないと既定の 800 × 200 で保存され、プレビューの縦横比と OBS のブラウザソースの大きさが、サンプルと違ってしまいます）
5. 「保存する」を押す。「OBS 用 URL と大きさ」の欄に出る URL を、OBS のブラウザソースの URL にする。幅と高さは、サンプルの「OBS のおすすめの大きさ」にする

## 気をつけること

- サンプルは、カメラの id が `cam1` と `cam2` の設定を前提にしています。自分の設定のカメラの id が違うときは、本文の `cam1`・`cam2` を書き換えてください。無いカメラの id を書くと、エディターに誤りが出ます。カメラが1台なら、`cam2` の行を消してください
- 見た目（大きさ、色、位置）は、本文の `<style>` を書き換えて変えられます
- 字の形（フォント）は、OBS の PC に入っているものを `font-family` に名前で書きます。前から順に探し、無ければ次のものを使います（サンプルは Windows に入っている日本語のフォントを並べ、最後は `sans-serif`）。名前は Windows の「設定」→「個人用設定」→「フォント」に出るものをそのまま書き、空白を含む名前は `"Yu Gothic UI"` のように `"` で囲みます。プレビューは見ている機器のフォントで描くので、OBS と違って見えることがあります
- 画面に出る文字（「受信なし」など）は日本語です。ほかの言葉にしたいときは、本文の文字を書き換えてください

## 回線の状況（カメラごと）

- 表示名の例: 回線の状況（カメラごと）
- 出るもの: カメラごとの名前、ビットレート、状態（OK / LOW / DOWN。色分け）。受信していないカメラは「受信なし」。
- 使う値: `cam1.name` `cam1.protocol` `cam1.kbps` `cam1.state`（cam2 も同じ）
- OBS のおすすめの大きさ: 幅 520 × 高さ 140

```html
<style>
.line-status { font-family: "BIZ UDPGothic", "Yu Gothic UI", "Meiryo", sans-serif; font-size: 30px; font-weight: bold; line-height: 1.4; color: white; text-shadow: 2px 2px 4px black, 0 0 6px black; }
.line-status .OK { color: lime; }
.line-status .LOW { color: orange; }
.line-status .DOWN { color: red; }
</style>
<div class="line-status">
  <div>{cam1.name}　{if cam1.protocol}{cam1.kbps:0} kbps{else}受信なし{end}　<span class="{cam1.state}">{cam1.state}</span></div>
  <div>{cam2.name}　{if cam2.protocol}{cam2.kbps:0} kbps{else}受信なし{end}　<span class="{cam2.state}">{cam2.state}</span></div>
</div>
```

## 待機中のお知らせ

- 表示名の例: 待機中のお知らせ
- 出るもの: 待機中だけ「しばらくお待ちください」。待機していないときは何も出さない。
- 使う値: `standby.owner`
- OBS のおすすめの大きさ: 幅 960 × 高さ 160

```html
<style>
.standby-notice { font-family: "BIZ UDPGothic", "Yu Gothic UI", "Meiryo", sans-serif; font-size: 56px; font-weight: bold; text-align: center; color: white; text-shadow: 3px 3px 6px black, 0 0 10px black; }
</style>
{if standby.owner != "none"}
<div class="standby-notice">しばらくお待ちください</div>
{end}
```

## 時計と配信時間

- 表示名の例: 時計と配信時間
- 出るもの: 今の時刻と、配信中なら配信している時間。
- 使う値: `now` `obs.streaming` `stream.elapsed`
- OBS のおすすめの大きさ: 幅 420 × 高さ 120

```html
<style>
.clock { font-family: "BIZ UDPGothic", "Yu Gothic UI", "Meiryo", sans-serif; font-weight: bold; color: white; text-shadow: 2px 2px 4px black, 0 0 6px black; }
.clock .now { font-size: 48px; }
.clock .elapsed { font-size: 30px; }
</style>
<div class="clock">
  <div class="now">{now:hm}</div>
  {if obs.streaming and stream.elapsed}
  <div class="elapsed">配信時間　{stream.elapsed:hms}</div>
  {end}
</div>
```

## 回線の注意の帯

- 表示名の例: 回線の注意の帯
- 出るもの: どれかのカメラが LOW か DOWN のときだけ、赤い帯に「回線が不安定です」とそのカメラ。
- 使う値: `cam1.state` `cam2.state` `cam1.name` `cam2.name`
- OBS のおすすめの大きさ: 幅 1280 × 高さ 100

```html
<style>
.bad-line { font-family: "BIZ UDPGothic", "Yu Gothic UI", "Meiryo", sans-serif; font-size: 40px; font-weight: bold; text-align: center; padding: 10px; color: white; background: #c00000cc; text-shadow: 2px 2px 4px black; }
</style>
{if cam1.state == "LOW" or cam1.state == "DOWN" or cam2.state == "LOW" or cam2.state == "DOWN"}
<div class="bad-line">
  回線が不安定です
  {if cam1.state == "LOW" or cam1.state == "DOWN"}　{cam1.name}（{cam1.state}）{end}
  {if cam2.state == "LOW" or cam2.state == "DOWN"}　{cam2.name}（{cam2.state}）{end}
</div>
{end}
```

## ビットレート（カメラ1）

- 表示名の例: ビットレート（カメラ1）
- 出るもの: カメラ1のビットレート（kbps）。状態で白 / 黄 / 赤に変わる（OK は白、LOW は黄、DOWN は赤）。背景は不透明度 0.6 の黒。受信していなければ「受信なし」。
- 使う値: `cam1.state` `cam1.protocol` `cam1.kbps`
- OBS のおすすめの大きさ: 幅 400 × 高さ 80

```html
<style>
.bitrate { display: inline-block; padding: 6px 16px; border-radius: 8px; background: rgba(0, 0, 0, 0.6); font-family: "BIZ UDPGothic", "Yu Gothic UI", "Meiryo", sans-serif; font-size: 40px; font-weight: bold; color: white; }
.bitrate.OK { color: white; }
.bitrate.LOW { color: yellow; }
.bitrate.DOWN { color: red; }
</style>
<div class="bitrate {cam1.state}">{if cam1.protocol}{cam1.kbps:0} kbps{else}受信なし{end}</div>
```
