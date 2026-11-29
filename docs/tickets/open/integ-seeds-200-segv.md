---
id: integ-seeds-200-segv
title: core の統合の試験が IRL_INTEG_SEEDS=200 以上で SIGSEGV
status: 設計待ち
priority: 低
kind: 保守
opened: 2026-11-29
closed: null
related: []
---
# [integ-seeds-200-segv] core の統合の試験が IRL_INTEG_SEEDS=200 以上で SIGSEGV

**状態**: 設計待ち / **優先**: 低 / **種別**: 保守

## 現象

IRL_INTEG_SEEDS を 200 以上にすると、core の統合の試験（internal/core/integration_fb_world_test.go の世界）が SIGSEGV で落ちる。世界側の wCont.find が nil を引く。S2-101a の前の commit（a6202c7）でも同じく落ちるので、S2-101a で入った失敗ではない。100 と 150 seed は通る。既定の seed 数では起きない

## 原因

## 処置案・裁定

試験の世界の wCont.find が nil を返す道を調べ、seed を 200 以上にしても落ちないようにする。直したら、H ありの OFF の照合が増えるよう乱数列の厚みも見直す（S2-101a の報告: 60 seed で H ありの照合 1 回）

## 修正内容

## 経緯

- 2026-11-29: 起票。
