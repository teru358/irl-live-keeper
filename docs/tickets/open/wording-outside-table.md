---
id: wording-outside-table
title: 文の表を通らない文（Go の誤りの英語、内部の誤りの日本語）
status: 設計待ち
priority: 低
kind: 保守
opened: 2026-11-29
closed: null
related: []
---
# [wording-outside-table] 文の表を通らない文（Go の誤りの英語、内部の誤りの日本語）

**状態**: 設計待ち / **優先**: 低 / **種別**: 保守

## 現象

文言の総点検（docs/superpowers/plans/2026-11-29-wording-audit.md）の 4-12。英語のまま出る文: mode_windows.go、args.go、initial_password.go、window_windows.go 296 行の Go の誤りの文。日本語のまま英語の画面に出うる内部の誤り: {error}・{reason} に差し込まれる文。S2-112a では窓を作れないときの文の製品名だけ直した。あわせて、小さな窓の MediaMTX の行を「接続中 / 未接続」の2つにしたので起動中が見分けられない（色の琥珀は残る）、fallback_of の {scenes} の「」の囲み方が決まっていない

## 原因

## 処置案・裁定

α1 のあと。誤りの文を i18n の鍵に移し、内部の誤りを差し込む所は、利用者向けの文と内部の詳しさを分ける。小さな窓の MediaMTX の起動中を出すかはユーザーに確かめる

## 修正内容

## 経緯

- 2026-11-29: 起票。
