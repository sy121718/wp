#!/usr/bin/env bash
# scripts/build-pgo.sh — 使用 Go 1.27 Profile-Guided Optimization (PGO) 构建生产二进制。
#
# 用法：
#   bash scripts/build-pgo.sh               # 采集核心热路径 CPU profile 并输出 ./app
#   bash scripts/build-pgo.sh -o bin/app    # 指定输出路径
#   bash scripts/build-pgo.sh --check       # 仅校验脚本依赖与 PGO 参数可用性，不落盘二进制
set -euo pipefail

OUT="app"
CHECK_ONLY=0
while [[ $# -gt 0 ]]; do
  case "$1" in
    -o) OUT="$2"; shift 2 ;;
    --check) CHECK_ONLY=1; shift ;;
    *) echo "未知参数: $1" >&2; exit 2 ;;
  esac
done

TMP_DIR="$(mktemp -d)"
trap 'rm -rf "$TMP_DIR"' EXIT

if [[ "$CHECK_ONLY" -eq 1 ]]; then
  go version
  go test -run=^$ -bench='BenchmarkJetFunc$' -benchtime=50ms -o "$TMP_DIR/engine.test" -cpuprofile="$TMP_DIR/cpu.pgo" ./pkg/view/engine/ >/dev/null
  go build -pgo="$TMP_DIR/cpu.pgo" -o "$TMP_DIR/app_pgo_verify" ./cmd
  echo "✓ PGO 构建链路验证通过"
  exit 0
fi

echo "· 采集模板引擎与构建器 CPU profile..."
go test -run=^$ -bench='BenchmarkJetFunc|BenchmarkSimpleAction' -benchtime=300ms -o "$TMP_DIR/engine.test" -cpuprofile="$TMP_DIR/engine.prof" ./pkg/view/engine/ >/dev/null
go test -run=^$ -bench='BenchmarkCompileNodeCache' -benchtime=300ms -o "$TMP_DIR/builder.test" -cpuprofile="$TMP_DIR/builder.prof" ./pkg/builder/ >/dev/null

echo "· 合并 profile 并执行 Go PGO 构建 → $OUT"
go tool pprof -proto "$TMP_DIR/engine.prof" "$TMP_DIR/builder.prof" > "$TMP_DIR/merged.pgo"
go build -pgo="$TMP_DIR/merged.pgo" -o "$OUT" ./cmd
echo "✓ PGO 生产构建完成: $OUT"
