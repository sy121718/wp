#!/usr/bin/env bash
set -euo pipefail
here=$(cd -- "$(dirname -- "$0")" && pwd)
repo=$(cd -- "$here/.." && pwd)
export GOMAXPROCS=${GOMAXPROCS:-3}
mode=${1:-full}
build_flags=()
test_flags=()
unset JETMEM_PROFILES
case "$mode" in
 high) scale=400; rounds=3; export JETMEM_WORKERS=${JETMEM_WORKERS:-24} ;;
 smoke) scale=1; rounds=1 ;;
 race|-race) mode=race; scale=2; rounds=1; build_flags=(-race) ;;
 full) scale=100; rounds=4 ;;
 profile) scale=100; rounds=4; test_flags=(-test.memprofilerate="${JETMEM_RATE:-65536}") ;;
 *) echo "用法: $0 smoke|full|high|race|profile [新建输出目录]" >&2; exit 2 ;;
esac
out=${2:-"${TMPDIR:-/tmp}/jet-$mode-$(date -u +%Y%m%dT%H%M%SZ)-$$"}
mkdir -- "$out"
out=$(cd -- "$out" && pwd)
export JETMEM_OUT=$out JETMEM_ROUNDS=${JETMEM_ROUNDS:-$rounds} JETMEM_WORKERS=${JETMEM_WORKERS:-6} JETMEM_SCALE=${JETMEM_SCALE:-$scale} JETMEM_SAMPLE_MS=${JETMEM_SAMPLE_MS:-5}
if [[ "$mode" == profile ]]; then export JETMEM_PROFILES="$out"; fi
cd "$repo"
echo "结果目录 $out"
{
 date --iso-8601=seconds
 go version
 git rev-parse HEAD
 git status --short -- pkg/view/engine
 sha256sum "$here/jet-memory.sh" pkg/view/engine/*.go
 echo "mode=$mode GOMAXPROCS=$GOMAXPROCS GOGC=${GOGC:-默认} GOMEMLIMIT=${GOMEMLIMIT:-默认} scale=$JETMEM_SCALE rounds=$JETMEM_ROUNDS workers=$JETMEM_WORKERS sample_ms=$JETMEM_SAMPLE_MS profile_rate=${JETMEM_RATE:-65536}"
} > "$out/environment.txt"
go test -p 2 -tags jetstress -c "${build_flags[@]}" -o "$out/engine.test" ./pkg/view/engine
cd "$repo/pkg/view/engine"
"$out/engine.test" -test.v -test.run '^TestJetMemoryStress$' -test.timeout=30m "${test_flags[@]}" 2>&1 | tee "$out/run.log"
test -s "$out/stages.csv"
if [[ "$mode" == profile ]]; then
 for sample in alloc_space inuse_space inuse_objects; do
  go tool pprof -top -sample_index="$sample" -base "$out/warm.pprof" "$out/engine.test" "$out/held.pprof" > "$out/$sample.top.txt"
 done
else
 rm -- "$out/engine.test"
fi
