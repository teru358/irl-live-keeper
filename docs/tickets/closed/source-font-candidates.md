---
id: source-font-candidates
title: ソースの本文で、PC に入っているフォント名の候補を出す
status: 見送り
priority: 低
kind: 機能
opened: 2026-11-27
closed: 2026-12-06
related: []
---
# [source-font-candidates] ソースの本文で、PC に入っているフォント名の候補を出す

**状態**: 見送り / **優先**: 低 / **種別**: 機能

## 現象

ソースの見た目では、OBS の PC に入っているフォントを CSS の font-family の名前で使う（spec v0.28 の方針。フォントのファイルは素材として上げない）。名前を正しく打つのが難しい。本体の PC に入っているフォントの一覧（Windows のフォントのフォルダや登録、Linux の fc-list）から、エディターで font-family の候補を出せるとよい。中継 PC の形では本体の PC と OBS の PC が違うことに注意

## 原因

## 処置案・裁定

## 修正内容

## 経緯

- 2026-11-27: 起票。
- 2026-12-06: 見送り理由 — 2026-12-06 のユーザーの決め（spec v0.80、S2-131）: 本体の PC と OBS の PC が違う形があり、フォント名が違っても次のフォントに変わるだけなので、候補は出さない。代わりに「新しく作る」の初めの本文に <style> とフォントの並び（"BIZ UDPGothic", "Yu Gothic UI", "Meiryo", sans-serif）を入れ、samples/README のサンプルも同じ並びにし、フォント名の書き方を足した
