#!/usr/bin/env bash
# 本机 Linux 打包回归，只执行离线命令，不启动服务。
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/../.."
work="$(mktemp -d)"
trap 'rm -rf -- "$work"' EXIT
export OUT_DIR="$work/release" RELEASE_SYMBOL_DIR="$work/debug files"

expect_rejection() {
  if ALLOW_CLEAN=1 OUT_DIR="$1" RELEASE_SYMBOL_DIR="$2" bash scripts/build-release.sh >"$work/failure" 2>&1; then
    echo "✗ 未拒绝冲突的发行路径" >&2
    exit 1
  fi
  grep -F "$3" "$work/failure"
}
expect_rejection "$OUT_DIR" "$OUT_DIR/private" "不能重叠"
expect_rejection "$OUT_DIR/child" "$OUT_DIR" "不能重叠"
expect_rejection "$OUT_DIR" "$work" "不能覆盖"
bash scripts/build-release.sh
expect_rejection "$OUT_DIR" "$work/another" "不能覆盖"
(cd "$OUT_DIR" && sha256sum -c SHA256SUMS)
(cd "$RELEASE_SYMBOL_DIR" && sha256sum -c SHA256SUMS)
cmp "$OUT_DIR/SHA256SUMS" "$RELEASE_SYMBOL_DIR/RELEASE_SHA256SUMS"

for app in go_wp wp; do
  original="$RELEASE_SYMBOL_DIR/$app.debug"
  release="$OUT_DIR/$app"
  [[ ! -e "$release.debug" && "$(stat -c %s "$original")" -gt "$(stat -c %s "$release")" ]]
  readelf -p .gnu_debuglink "$release" | grep -aF "$app.debug"
  go tool nm "$original" | grep -E ' T main\.main$'
  go version -m "$original" | tail -n +2 > "$work/original"
  go version -m "$release" | tail -n +2 > "$work/release-info"
  cmp "$work/original" "$work/release-info"
done

check_output() {
  "$RELEASE_SYMBOL_DIR/$1.debug" "$2" > "$work/original"
  "$OUT_DIR/$1" "$2" > "$work/output"
  test -s "$work/output"
  cmp "$work/original" "$work/output"
}
check_output go_wp -schema-digest
check_output go_wp -lang-digest
check_output wp version
echo "✓ 调试原件、发行程序和摘要均已核验"
