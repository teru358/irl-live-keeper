#!/usr/bin/env bash
# 配布物を作る（S2-96）。
#
#   scripts/release.sh v0.1.0-alpha.1
#
# 出すもの（dist/ は .gitignore）:
#   dist/irl-live-keeper_<版>_windows_amd64.zip
#   dist/irl-live-keeper_<版>_linux_amd64.tar.gz
#   dist/SHA256SUMS
#
# MediaMTX は公式の配布物を取ってきて、SHA-256 が THIRD_PARTY_NOTICES.md の値と同じことを確かめてから、
# 中の mediamtx(.exe) だけを改変せずに取り出して入れる（違えば止まる）。公式の mediamtx.yml は入れない。
# 本体と MediaMTX のほかに、文書、ライセンス（licenses/ の全文を THIRD_PARTY_LICENSES.txt の1つにまとめる）、samples/ の README 2つ（ソースのサンプル）を入れる。
# 必要なもの: bash、go、curl、sha256sum、unzip、zip、GNU tar、gzip（objdump があれば Windows の exe のアイコンも確かめる）。
# タグも Release も作らない（人が、確かめてから行う）。
set -euo pipefail
export LC_ALL=C

VERSION="${1:-}"
if [[ ! "$VERSION" =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$ ]]; then
  echo "usage: scripts/release.sh <version>   (例: v0.1.0-alpha.1)" >&2
  exit 2
fi

# --- 同梱する MediaMTX（THIRD_PARTY_NOTICES.md の表と同じ値。scripts/scripts_test.go が照らす） ---
MEDIAMTX_VERSION=v1.21.4
MEDIAMTX_BASE_URL="https://github.com/bluenviron/mediamtx/releases/download/${MEDIAMTX_VERSION}"
MEDIAMTX_WINDOWS_FILE="mediamtx_${MEDIAMTX_VERSION}_windows_amd64.zip"
MEDIAMTX_WINDOWS_SHA256=835645b2700ffce4d2b6cb04bfa0aadce95335da6dfc0d7c2114e6da585734f8
MEDIAMTX_LINUX_FILE="mediamtx_${MEDIAMTX_VERSION}_linux_amd64.tar.gz"
MEDIAMTX_LINUX_SHA256=be0c05d9c8af8338116977e7f1c3fcb409fbf882075e5ab075cf8baad76a59d2
# --- ここまで ---

VERSION_PKG=github.com/teru358/irl-live-keeper/internal/version.Version

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

WORK="$(mktemp -d "${TMPDIR:-/tmp}/irl-live-keeper-release.XXXXXX")"
trap 'rm -rf "$WORK"' EXIT

# 同じ内容から同じ並びと時刻の archive ができるようにする（時刻は最後の commit。なければ固定の値）
EPOCH="${SOURCE_DATE_EPOCH:-$(git log -1 --format=%ct 2>/dev/null || echo 1767225600)}"

DIST="$ROOT/dist"
NAME="irl-live-keeper_${VERSION}"
mkdir -p "$DIST"
rm -f "$DIST/${NAME}_windows_amd64.zip" "$DIST/${NAME}_linux_amd64.tar.gz" "$DIST/SHA256SUMS"

fetch() { # <file> <sha256>: 取ってきて、SHA-256 を確かめる。違えば止まる
  local file="$1" want="$2"
  mkdir -p "$WORK/download"
  curl -fsSL --proto '=https' --tlsv1.2 -o "$WORK/download/$file" "$MEDIAMTX_BASE_URL/$file"
  local got
  got="$(sha256sum "$WORK/download/$file" | cut -d' ' -f1)"
  if [[ "$got" != "$want" ]]; then
    echo "SHA-256 が違う: $file" >&2
    echo "  期待: $want" >&2
    echo "  実際: $got" >&2
    exit 1
  fi
}

bundle_licenses() { # <out>: licenses/ のファイルの全文を、名前の順に1つのファイルにまとめる（ユーザーの決め 2026-12-06。フォルダは入れない）
  local out="$1" f n=0
  {
    printf '%s\n' "Third-party licenses (full texts) / 第三者ソフトウェアのライセンスの全文" "" \
      "This file holds every file of licenses/ in the source repository, in name order: https://github.com/teru358/irl-live-keeper/tree/${VERSION}/licenses" \
      "See THIRD_PARTY_NOTICES.md for what each one is for. / それぞれが何のライセンスかは THIRD_PARTY_NOTICES.md を見てください。"
    while IFS= read -r f; do
      printf '\n==============================================================================\n%s\n==============================================================================\n\n' "$f"
      cat "$f"
      [[ -z "$(tail -c1 "$f")" ]] || printf '\n'
    done < <(find licenses -type f | sort)
  } > "$out"
  n="$(find licenses -type f | wc -l)"
  if [[ "$(grep -c '^licenses/' "$out")" -lt "$n" ]]; then
    echo "THIRD_PARTY_LICENSES.txt に licenses/ のファイルがそろっていない" >&2
    exit 1
  fi
}

copy_common() { # <stage>: 両方の版に入れる文書とライセンス
  local stage="$1"
  cp README.md README.en.md DETAILS.md DETAILS.en.md LICENSE THIRD_PARTY_NOTICES.md "$stage/"
  bundle_licenses "$stage/THIRD_PARTY_LICENSES.txt"
  mkdir -p "$stage/samples"
  cp samples/README.md samples/README.en.md "$stage/samples/"
}

normalize() { # <stage-parent>: 権限と時刻をそろえる
  find "$1" -type d -exec chmod 755 {} +
  find "$1" -type f -exec chmod 644 {} +
  find "$1" -type f \( -name irl-live-keeper -o -name mediamtx -o -name irl-live-keeper.exe -o -name mediamtx.exe \) -exec chmod 755 {} +
  find "$1" -exec touch -h -d "@$EPOCH" {} +
}

# ---------- Windows ----------
echo "== windows/amd64 =="
fetch "$MEDIAMTX_WINDOWS_FILE" "$MEDIAMTX_WINDOWS_SHA256"
WIN_STAGE="$WORK/windows/$NAME"
mkdir -p "$WIN_STAGE"
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-H=windowsgui -X ${VERSION_PKG}=${VERSION}" \
  -o "$WIN_STAGE/irl-live-keeper.exe" ./cmd/irl-live-keeper
# アイコンの .syso（cmd/irl-live-keeper/rsrc_windows_amd64.syso）が exe に入ったことを確かめる
if command -v objdump >/dev/null 2>&1; then
  if ! objdump -h "$WIN_STAGE/irl-live-keeper.exe" | grep -q '\.rsrc'; then
    echo "irl-live-keeper.exe に .rsrc（アイコン）がない" >&2
    exit 1
  fi
else
  echo "warning: objdump がないので、exe のアイコン（.rsrc）は確かめていない" >&2
fi
# 取り出すのは mediamtx.exe だけ（ほかのパスは書き出さない）
unzip -p "$WORK/download/$MEDIAMTX_WINDOWS_FILE" mediamtx.exe > "$WIN_STAGE/mediamtx.exe"
[[ -s "$WIN_STAGE/mediamtx.exe" ]] || { echo "zip に mediamtx.exe がない" >&2; exit 1; }
copy_common "$WIN_STAGE"
normalize "$WORK/windows"
(cd "$WORK/windows" && find "$NAME" | sort | zip -X -D -q "$DIST/${NAME}_windows_amd64.zip" -@)

# ---------- Linux ----------
echo "== linux/amd64 =="
fetch "$MEDIAMTX_LINUX_FILE" "$MEDIAMTX_LINUX_SHA256"
LINUX_STAGE="$WORK/linux/$NAME"
mkdir -p "$LINUX_STAGE"
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-X ${VERSION_PKG}=${VERSION}" \
  -o "$LINUX_STAGE/irl-live-keeper" ./cmd/irl-live-keeper
# 取り出すのは mediamtx だけ（tar の標準出力へ。ほかのパスは書き出さない）
tar -xzOf "$WORK/download/$MEDIAMTX_LINUX_FILE" mediamtx > "$LINUX_STAGE/mediamtx"
[[ -s "$LINUX_STAGE/mediamtx" ]] || { echo "tar.gz に mediamtx がない" >&2; exit 1; }
copy_common "$LINUX_STAGE"
cp irl-live-keeper.service "$LINUX_STAGE/"
normalize "$WORK/linux"
(cd "$WORK/linux" && tar --sort=name --owner=0 --group=0 --numeric-owner --mtime="@$EPOCH" -cf - "$NAME" | gzip -n -9 > "$DIST/${NAME}_linux_amd64.tar.gz")

# ---------- 確かめる ----------
if [[ "$(go env GOHOSTOS)/$(go env GOHOSTARCH)" == "linux/amd64" ]]; then
  got="$("$LINUX_STAGE/irl-live-keeper" --version)"
  if [[ "$got" != "irl-live-keeper ${VERSION}" ]]; then
    echo "--version が合わない: $got" >&2
    exit 1
  fi
fi

check_entries() { # <list-file> <entry>...
  local list="$1"
  shift
  for e in "$@"; do
    grep -qx -- "$NAME/$e" "$list" || { echo "archive に $e がない" >&2; exit 1; }
  done
}
COMMON_ENTRIES=(README.md README.en.md DETAILS.md DETAILS.en.md LICENSE THIRD_PARTY_NOTICES.md THIRD_PARTY_LICENSES.txt samples/README.md samples/README.en.md)
unzip -Z1 "$DIST/${NAME}_windows_amd64.zip" | sed 's|/$||' > "$WORK/windows.list"
tar -tzf "$DIST/${NAME}_linux_amd64.tar.gz" | sed 's|/$||' > "$WORK/linux.list"
check_entries "$WORK/windows.list" irl-live-keeper.exe mediamtx.exe "${COMMON_ENTRIES[@]}"
check_entries "$WORK/linux.list" irl-live-keeper mediamtx irl-live-keeper.service "${COMMON_ENTRIES[@]}"
# ライセンスは1つのファイルにまとめ、licenses/ のフォルダは入れない
if grep -q "^$NAME/licenses" "$WORK/windows.list" "$WORK/linux.list"; then
  echo "licenses/ のフォルダが入っている" >&2
  exit 1
fi
# 公式の設定ファイルは入れない
if grep -q 'mediamtx\.yml' "$WORK/windows.list" "$WORK/linux.list"; then
  echo "mediamtx.yml が入っている" >&2
  exit 1
fi

(cd "$DIST" && sha256sum "${NAME}_windows_amd64.zip" "${NAME}_linux_amd64.tar.gz" > SHA256SUMS)
echo "== done =="
cat "$DIST/SHA256SUMS"
