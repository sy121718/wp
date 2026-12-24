#!/usr/bin/env bash
# 只在指定提交的独立快照验证一个工具。报告保存在临时目录，仓库锁文件永不写入。
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."
case ${1:-} in
  esbuild) module=github.com/evanw/esbuild ;;
  tsgo) module=github.com/microsoft/typescript-go ;;
  *) echo '请选择 tsgo 或 esbuild。' >&2; exit 2 ;;
esac
[[ $# -ge 2 && $# -le 3 && $2 =~ ^(latest|v[0-9][a-zA-Z0-9.+-]*)$ ]] || { echo '请指定版本或 latest，可另指定提交。' >&2; exit 2; }
commit=$(git rev-parse --verify --end-of-options "${3:-HEAD}^{commit}")
out=$(mktemp -d)
echo "提交 $commit，报告 $out"
mkdir "$out/src"
trap 'rm -rf "$out/src"' EXIT
git archive "$commit" | tar -x -C "$out/src"
cd "$out/src"
export GOWORK=off
cp go.mod go.sum "$out/"
locked=$(go list -m -f '{{.Version}}' "$module")
# 要求版本解析和候选下载只在隔离副本中发生。直接运行模块工具，不调用试验入口自身。
measure() {
  local tag=$1
  go list -m github.com/microsoft/typescript-go github.com/evanw/esbuild
  go tool tsgo --version
  go run ./cmd/workbench-contracts
  if [[ -f tsconfig.declarations.json ]]; then
    go tool tsgo -p tsconfig.declarations.json --noEmit --skipLibCheck false
  fi
  go tool tsgo -p tsconfig.json --noEmit --skipLibCheck false
  go run ./cmd/assetbuild >"$out/$tag.assets"
  go run ./cmd/assetbuild -check
  go run ./cmd/workbench-contracts -check
  find internal pkg -type f -name '*.d.ts' -print0 | LC_ALL=C sort -z | xargs -0 sha256sum >"$out/$tag.types"
  find internal pkg -type f \( -name '*.js' -o -name '*.js.gz' -o -name '*.css' -o -name '*.css.gz' \) -print0 |
    LC_ALL=C sort -z | xargs -0 sha256sum >"$out/$tag.files"
  wc -c internal/templates/static/js/{editor-app/bundle.min.js,ui/admin-ui.bundle.min.js}{,.gz}
  node --test pkg/view/ui/assets/js/ui/read-browser.test.cjs
}
# 首次检出缺少 go:embed 的 JS，先生成一次供契约工具编译。
go run ./cmd/assetbuild >"$out/bootstrap.assets"
measure base 2>&1 | tee "$out/base.log"
candidate() {
  version=$(go list -m -f '{{.Version}}' "$module@$2")
  echo "$module $locked → $version"
  if [[ $version == "$locked" ]]; then
    echo '候选与当前锁相同，未发生版本切换。'
    return 3
  fi
  go mod edit -require="$module@$version"
  go mod download "$module@$version"
  [[ $(go list -m -f '{{.Version}}' "$module") == "$version" ]]
  measure candidate
}
set +e
(set -e; candidate "$@") >"$out/candidate.log" 2>&1
result=$?
cat "$out/candidate.log"
set -e
cp "$out/go.mod" "$out/go.sum" .
measure restored 2>&1 | tee "$out/restored.log"
for f in go.mod go.sum; do cmp "$out/$f" "$f"; done
for kind in types files; do
  cmp "$out/base.$kind" "$out/restored.$kind"
  if [[ -f $out/candidate.$kind ]]; then
    diff -u "$out/base.$kind" "$out/candidate.$kind" >"$out/$kind.diff" || [[ $? == 1 ]]
    echo "$kind 差异行数 $(wc -l <"$out/$kind.diff")"
  fi
done
echo '已还原锁文件，声明与 JS/CSS 及其 gzip 副本逐文件一致。'
exit "$result"
