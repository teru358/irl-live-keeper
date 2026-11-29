---
id: scene-kind-hidden-camera
title: シーンの一覧の種類と待機先が、本体の隠したカメラで変わる（switcher と数え方が違う）
status: 是正済
priority: 中
kind: 不具合
opened: 2026-11-29
closed: 2026-11-29
related: []
---
# [scene-kind-hidden-camera] シーンの一覧の種類と待機先が、本体の隠したカメラで変わる（switcher と数え方が違う）

**状態**: 是正済 / **優先**: 中 / **種別**: 不具合

## 現象

S2-102 の気になった点7: 配信開始の直後は待機のシーンのカードが「Camera、Camera2、T-A、T-B、T-Sub の待機先」、数秒後は「Camera、T-A、T-B の待機先」。core の snapshot.go の sceneDetails が scenemap.CamerasIn(*m, uuid, nil, true) を hiddenByTool=nil で呼ぶため、本体が隠した項目（カメラ 2 の on_bad=隠す）を映らないと数え、シーンの種類と fallback_of が OBS の項目の表示の今の状態で変わる。switcher（fallback_machine.go、items.go）は本体が隠した項目を映ると数えるので、一覧の表示と実際の切替の数え方が違う。S2-103b で、画面は配信の開始・終了とカメラの状態の変化でシーンの一覧をすぐ読み直す形にした（害はない）

## 原因

## 処置案・裁定

指揮者の推し: sceneDetails に HiddenEntries（本体が隠した記録）を渡し、CamerasInWith で本体が隠した項目を映ると数える（switcher と同じ数え方。一覧は隠す前後で変わらず、Camera2・T-Sub はいつも待機先の親に入る）。S2-102 の確認役は「あとのほう（外れる）が正しいと思われる」と書いたので、ユーザーに確かめてから直す

## 修正内容

- 2026-11-29: S2-107: core の sceneDetails が HiddenEntries を受け取り、本体が隠した項目を映ると数える（switcher の validEntry と同じ条件）。隠す前後でシーンの種類と待機先の親が変わらないことを Go の試験で確かめた

## 経緯

- 2026-11-29: 起票。
- 2026-11-29: 状態: 実装待ち — 2026-11-29 のユーザーの決め: 実際の切替にそろえる（本体が隠したカメラもシーンの一覧で映ると数える）。spec v0.48。S2-107 で直す
- 2026-11-29: 是正内容 — S2-107: core の sceneDetails が HiddenEntries を受け取り、本体が隠した項目を映ると数える（switcher の validEntry と同じ条件）。隠す前後でシーンの種類と待機先の親が変わらないことを Go の試験で確かめた
