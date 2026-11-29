---
id: phone-open-strict-cookie
title: スマホで開くの URL を外のアプリから開くと、ログインの画面になる（SameSite=Strict）
status: 実装中
priority: 高
kind: 不具合
opened: 2026-11-29
closed: null
related: []
---
# [phone-open-strict-cookie] スマホで開くの URL を外のアプリから開くと、ログインの画面になる（SameSite=Strict）

**状態**: 実装中 / **優先**: 高 / **種別**: 不具合

## 現象

Android の Chrome で、スマホで開くの QR から URL を開くと、ログインの画面に飛ばされる（2026-11-29 ユーザー）。指揮者が chromium で再現: 別のサイトのページからリンクで /auth/once を開くと、合言葉は使われ（移り先は /。?login でない）Cookie も付くが、/ の画面の要求に Cookie が送られずログインの画面になる。同じ窓の fetch('/api/status') は 200。読み直してもログインの画面のまま（外から始まった移動の扱いが続く）。アドレス欄に直に入れて開くとログインできる。原因は /auth/once の 303 の移り先 / が、外から始まった移り先の列なので SameSite=Strict の Cookie が送られないこと

## 原因

## 処置案・裁定

S2-102 のあと。案1（推し）: /auth/once は Cookie を付けたあと、303 でなく、同じオリジンから / へ移る小さな HTML（meta refresh か location.replace）を返す。Strict は保つ。案2: ログインの画面の JS が始めに /api/status を読み、200 ならそのまま location.replace('/') する（読み直しでログインの画面に残る場合も救う）。案3: Cookie を SameSite=Lax にする（書き換えは独自ヘッダーで守っているので CSRF は保てるが、spec 5章「認証」の決め直しが要る）。案1と案2を合わせるのがよい。spec 5章「使い捨ての合言葉」の「すぐ / へ移る」の書き方を直す

## 修正内容

## 経緯

- 2026-11-29: 起票。
- 2026-11-29: 状態: 実装中 — S2-104（8655c0a）で直した。/auth/once は同じオリジンの HTML（meta refresh とリンク）から / へ移り、ログインの画面はログイン済みなら入る。chromium で再現の手順（別のサイトのページからリンク）が直ったことを確かめた。Android の実機は S2-106 で確かめてから閉じる
