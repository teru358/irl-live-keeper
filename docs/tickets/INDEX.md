# チケット一覧

自動生成: `ticket.py index` (tickets skill)。手で編集しない。
未完了: 15 件。完了分は closed/。

## 裁定待ち (1)

### 機能 (1)

| id | 優先 | 起票 | 概要 |
|---|---|---|---|
| [status-warning-heading-empty](open/status-warning-heading-empty.md) | 低 | 2026-11-28 | 「状態」の「注意」が、注意がないときも見出しとボタンだけ出る |

## 設計待ち (14)

### 機能 (10)

| id | 優先 | 起票 | 概要 |
|---|---|---|---|
| [source-unknown-name-reason](open/source-unknown-name-reason.md) | 中 | 2026-11-27 | 「直しが要る」と書きかけの誤りに、知らない値の名前を出す |
| [camera-placeholder-video](open/camera-placeholder-video.md) | 中 | 2026-12-04 | カメラの仮の映像を送り、OBS で配置しやすくする |
| [ntfy-notify](open/ntfy-notify.md) | 低 | 2026-11-24 | ntfy で回線の悪化と待機の切り替えをスマホに知らせる（検討） |
| [unused-camera-display](open/unused-camera-display.md) | 低 | 2026-11-25 | 今のコレクションにメディアソースがないカメラを、警告でなく「使っていない」と出す（検討） |
| [source-value-meanings](open/source-value-meanings.md) | 低 | 2026-11-27 | 値の一覧の意味の文を分かりやすくする（camera.hidden、時間の書き方） |
| [source-values-open-state](open/source-values-open-state.md) | 低 | 2026-11-27 | 「値の一覧」を開いた状態を覚える |
| [regenerate-button-placement](open/regenerate-button-placement.md) | 低 | 2026-11-28 | カメラごとの送信用パスワードの作り直しを「送り先」の外に置くか |
| [stream-history](open/stream-history.md) | 低 | 2026-11-28 | 配信の記録と直近10分のグラフ（区切り3 全体。後回し） |
| [camera-level-fallback](open/camera-level-fallback.md) | 低 | 2026-11-29 | シーンの中のカメラごとに待機先を割り振る（将来） |
| [admin-bind-address](open/admin-bind-address.md) | 低 | 2026-12-05 | 管理ページの待ち受けを特定のアドレスに絞る（サーバー・VPN 向け） |

### 保守 (3)

| id | 優先 | 起票 | 概要 |
|---|---|---|---|
| [integ-seeds-200-segv](open/integ-seeds-200-segv.md) | 低 | 2026-11-29 | core の統合の試験が IRL_INTEG_SEEDS=200 以上で SIGSEGV |
| [supervisor-backoff-flake](open/supervisor-backoff-flake.md) | 低 | 2026-11-29 | supervisor の TestBackoffResetsAfterStableRun が負荷のあるとき落ちる |
| [wording-outside-table](open/wording-outside-table.md) | 低 | 2026-11-29 | 文の表を通らない文（Go の誤りの英語、内部の誤りの日本語） |

### 優先未設定 (1)

| id | 優先 | 起票 | 概要 |
|---|---|---|---|
| [config-schema-version](open/config-schema-version.md) | 未設定 | 2026-12-10 | 設定ファイルの形の版と、起動時の書き直し |

