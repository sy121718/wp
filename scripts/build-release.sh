#!/usr/bin/env bash
# build-release.sh — 构建可复现的 go_wp 单实例发行目录。
# 本机 Linux 可指定 RELEASE_SYMBOL_DIR，完整调试原件另存于发行目录之外。
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"
OUT_DIR="${OUT_DIR:-$ROOT_DIR/dist/release}"
TARGET_OS="${GOOS:-$(go env GOOS)}"
TARGET_ARCH="${GOARCH:-$(go env GOARCH)}"
GIT_SHA="$(git rev-parse --short HEAD 2>/dev/null || echo unknown)"
BUILD_TIME="$(date -u +%Y-%m-%dT%H:%M:%SZ)"

SYMBOL_DIR="${RELEASE_SYMBOL_DIR:-}"
SYMBOL_STAGE=""
if [[ -n "$SYMBOL_DIR" ]]; then
  [[ "$TARGET_OS" == linux && "$TARGET_OS" == "$(go env GOHOSTOS)" && "$TARGET_ARCH" == "$(go env GOHOSTARCH)" ]] ||
    { echo "✗ 分离符号仅支持本机 Linux 目标" >&2; exit 1; }
  if ! objcopy --version | grep '^GNU objcopy' >/dev/null || ! command -v readelf >/dev/null; then
    echo "✗ 分离符号需要 GNU objcopy 和 readelf" >&2
    exit 1
  fi
  if [[ -e "$SYMBOL_DIR" || -L "$SYMBOL_DIR" || -e "$OUT_DIR" || -L "$OUT_DIR" ]]; then
    echo "✗ 分离符号时发行和符号目录必须都是新路径，不能覆盖已有文件" >&2
    exit 1
  fi
  SYMBOL_DIR="$(realpath -m -- "$SYMBOL_DIR")"
  OUT_DIR="$(realpath -m -- "$OUT_DIR")"
  if [[ "$SYMBOL_DIR/" == "$OUT_DIR/"* || "$OUT_DIR/" == "$SYMBOL_DIR/"* ]]; then
    echo "✗ 发行目录与符号目录不能重叠" >&2
    exit 1
  fi
fi

if [ -e "$OUT_DIR" ] && [ "${ALLOW_CLEAN:-0}" != "1" ] && [ -n "$(ls -A "$OUT_DIR" 2>/dev/null || true)" ]; then
  echo "✗ 输出目录非空：$OUT_DIR（换新目录或显式设置 ALLOW_CLEAN=1）" >&2
  exit 1
fi

PARENT_DIR="$(dirname "$OUT_DIR")"
mkdir -p "$PARENT_DIR"
STAGE_DIR="$(mktemp -d "$PARENT_DIR/.release-stage.XXXXXX")"
cleanup() {
  rm -rf -- "$STAGE_DIR"
  if [[ -n "$SYMBOL_STAGE" ]]; then rm -rf -- "$SYMBOL_STAGE"; fi
}
trap cleanup EXIT
mkdir -p "$STAGE_DIR/scripts"

CGO_ENABLED=0 GOOS="$TARGET_OS" GOARCH="$TARGET_ARCH" go build -o "$STAGE_DIR/go_wp" ./cmd
CGO_ENABLED=0 GOOS="$TARGET_OS" GOARCH="$TARGET_ARCH" go build -o "$STAGE_DIR/wp" ./cmd/wp
if [[ -n "$SYMBOL_DIR" ]]; then
  mkdir -p -- "$(dirname "$SYMBOL_DIR")"
  SYMBOL_STAGE="$(mktemp -d "$(dirname "$SYMBOL_DIR")/.symbols-stage.XXXXXX")"
  for app in go_wp wp; do
    original="$SYMBOL_STAGE/$app.debug"
    mv -- "$STAGE_DIR/$app" "$original"
    readelf -SW "$original" | grep -E '[[:space:]]\.debug_info[[:space:]]' >/dev/null ||
      { echo "✗ $app 缺少调试信息，请检查 GOFLAGS" >&2; exit 1; }
    objcopy --strip-all --add-gnu-debuglink="$original" "$original" "$STAGE_DIR/$app"
    original_id="$(go tool buildid "$original")"
    release_id="$(go tool buildid "$STAGE_DIR/$app")"
    [[ -n "$original_id" && "$original_id" == "$release_id" ]] ||
      { echo "✗ $app 分离符号后的构建 ID 不匹配" >&2; exit 1; }
  done
fi
cp config.yaml.example "$STAGE_DIR/config.yaml.example"
for script in backup.sh restore.sh schema-adopt.sh rls-role-setup.sh init-db-extensions.sh; do
  cp "scripts/$script" "$STAGE_DIR/scripts/$script"
  chmod +x "$STAGE_DIR/scripts/$script"
done

mapfile -t SCHEMA_INFO < <(go run ./cmd/schema-digest)
[ "${#SCHEMA_INFO[@]}" -eq 2 ] || { echo "✗ schema 摘要输出不完整" >&2; exit 1; }
SCHEMA_DIGEST="${SCHEMA_INFO[0]}"
SCHEMA_VERSION="${SCHEMA_INFO[1]}"
LANG_DIGEST="$(go run ./cmd/lang-digest)"
[[ "$SCHEMA_DIGEST" =~ ^[0-9a-fA-F]{64}$ ]] || { echo "✗ schema 摘要格式错误" >&2; exit 1; }
[[ "$LANG_DIGEST" =~ ^[0-9a-fA-F]{64}$ ]] || { echo "✗ lang 摘要格式错误" >&2; exit 1; }
[ -n "$SCHEMA_VERSION" ] || { echo "✗ schema 版本为空" >&2; exit 1; }

cat > "$STAGE_DIR/RELEASE_MANIFEST" <<EOF
app=go_wp
git_commit=${GIT_SHA}
build_time=${BUILD_TIME}
goos=${TARGET_OS}
goarch=${TARGET_ARCH}
schema_digest=${SCHEMA_DIGEST}
schema_version=${SCHEMA_VERSION}
lang_digest=${LANG_DIGEST}
layout=single-instance
persistent_paths=config.yaml,public/logs,public/storage,public/runtime/artifacts,data/caddy
external_dependencies=bash,psql,pg_dump,pg_restore,python3
EOF

EXPECTED=(go_wp wp config.yaml.example RELEASE_MANIFEST scripts/backup.sh scripts/restore.sh scripts/schema-adopt.sh scripts/rls-role-setup.sh scripts/init-db-extensions.sh)
(
  cd "$STAGE_DIR"
  sha256sum "${EXPECTED[@]}" > SHA256SUMS
  sha256sum -c SHA256SUMS >/dev/null
)

# mv -n 在目标已存在时也可能返回成功，必须确认暂存目录确实已移走。
publish_new_dir() {
  mv -nT -- "$1" "$2"
  [[ ! -e "$1" ]] || { echo "✗ 目标已存在，未覆盖：$2" >&2; exit 1; }
}
if [[ -n "$SYMBOL_DIR" ]]; then
  cp "$STAGE_DIR/SHA256SUMS" "$SYMBOL_STAGE/RELEASE_SHA256SUMS"
  (
    cd "$SYMBOL_STAGE"
    sha256sum go_wp.debug wp.debug RELEASE_SHA256SUMS > SHA256SUMS
    sha256sum -c SHA256SUMS >/dev/null
  )
  publish_new_dir "$SYMBOL_STAGE" "$SYMBOL_DIR"
  SYMBOL_STAGE=""
  echo "✓ 完整调试原件及对应发行校验清单：$SYMBOL_DIR"
  publish_new_dir "$STAGE_DIR" "$OUT_DIR"
else
  if [ -e "$OUT_DIR" ]; then
    [ "${ALLOW_CLEAN:-0}" = "1" ] || { echo "✗ 不能覆盖已有发行目录" >&2; exit 1; }
    rm -rf "$OUT_DIR"
  fi
  mv "$STAGE_DIR" "$OUT_DIR"
fi
trap - EXIT
echo "✓ 发行包生成完成：$OUT_DIR"
echo "  校验： (cd $OUT_DIR && sha256sum -c SHA256SUMS)"
