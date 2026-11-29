---
id: supervisor-backoff-flake
title: supervisor の TestBackoffResetsAfterStableRun が負荷のあるとき落ちる
status: 設計待ち
priority: 低
kind: 保守
opened: 2026-11-29
closed: null
related: []
---
# [supervisor-backoff-flake] supervisor の TestBackoffResetsAfterStableRun が負荷のあるとき落ちる

**状態**: 設計待ち / **優先**: 低 / **種別**: 保守

## 現象

2026-11-29、全体の go test を Codex のレビューと同時に流したとき1回落ちた: supervisor_test.go:156 待ち時間 = [1s 2s 4s 8s], want [1s 2s 1s 2s]。単独で -count=5 では通る（S2-111 の worktree と main の両方）。安定して動いた時間を実時間で測っていて、負荷で『安定した』と見なされず待ち時間が戻らないと見られる

## 原因

## 処置案・裁定

試験の時計を差し替えられる形にするか、安定と見なす時間に余裕を持たせて、実時間の負荷で結果が変わらないようにする（S2-90c の結合の試験の直し方と同じ考え）

## 修正内容

## 経緯

- 2026-11-29: 起票。
