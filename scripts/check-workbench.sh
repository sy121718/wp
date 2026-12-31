#!/usr/bin/env bash
# 工作台完整检查入口：Node 仅用于开发验证，不参与生产资产构建。
#
# 定向执行：本脚本不再无条件跑整个模板/构建大包。
#   --contracts   只跑生成契约检查（go run ./cmd/workbench-contracts -check）
#   --go          只跑工作台 Go 用例
#   --node        只跑 Node 契约用例
#   --browser     单独跑主题与画布浏览器回归，不包含在默认检查中
#   默认          三者都跑（等价于原行为，但目标缺失会明确报错）
set -euo pipefail
cd "$(dirname "$0")/.."
if ! command -v node >/dev/null 2>&1; then
    echo "缺少 Node，请通过 vfox 准备测试运行时；工作台检查不能跳过。" >&2
    exit 1
fi

# 检查目标必须真实存在：路径搬走后不能让检查静默通过。
require_dir() {
    if [[ ! -d "$1" ]]; then
        echo "✗ 工作台检查目标不存在：$1（包移动后必须同步更新本脚本）" >&2
        exit 1
    fi
}
for dir in cmd/workbench-contracts internal/module/workbench/http public/test/workbench/feature; do
    require_dir "$dir"
done

export GOWP_REQUIRE_NODE=1

mode="${1:-all}"
case "$mode" in
    --contracts|--go|--node|--browser|all) ;;
    *) echo "未知参数：$mode（可用 --contracts / --go / --node / --browser）" >&2; exit 1 ;;
esac

# 空匹配和整项跳过时 go test 也可能返回成功，逐个核对顶层用例的完成记录。
run_browser_group() {
    local package="$1" tags="$2" output name
    shift 2
    local IFS='|'
    local -a options=(-count=1 -v -run "^($*)$")
    if [[ -n "$tags" ]]; then
        options+=(-tags "$tags")
    fi
    printf '工作台专项 %s  %s\n' "$package" "$*"
    if ! output=$(go test "${options[@]}" "$package" 2>&1); then
        printf '%s\n工作台专项执行失败：%s\n' "$output" "$package" >&2
        return 1
    fi
    printf '%s\n' "$output"
    if grep -Eq '^[[:space:]]*--- SKIP:' <<<"$output"; then
        echo "工作台专项不允许跳过用例：$package" >&2
        return 1
    fi
    for name in "$@"; do
        if ! grep -Eq "^--- PASS: $name \\([0-9.]+s\\)$" <<<"$output"; then
            echo "工作台专项缺少通过记录：$package $name，请检查用例名、构建标签及运行条件。" >&2
            return 1
        fi
    done
}

if [[ "$mode" == "--browser" ]]; then
    run_browser_group ./public/test/architecture/templates "" TestBackendThemeLayerOrder TestBackendScaleAndStackTokens
    run_browser_group ./public/test/viewtest/templates uitest TestConsoleThemeBrowser
    GOWP_CANVAS_PATCH_BROWSER=1 run_browser_group ./pkg/builder/editor "" TestCanvasNodePatchRealBrowser
    GOWP_EDITOR_BROWSER=1 run_browser_group ./internal/module/workbench/http "" \
        TestEditorAICanvasBrowser TestEditorOverlayBrowser TestEditorBridgeNodePatchRealBrowser
    exit 0
fi

if [[ "$mode" == "--contracts" || "$mode" == "all" ]]; then
    go run ./cmd/workbench-contracts -check
fi

if [[ "$mode" == "--go" || "$mode" == "all" ]]; then
    go test -count=1 ./internal/module/workbench/http ./public/test/workbench/feature
fi

if [[ "$mode" == "--node" || "$mode" == "all" ]]; then
    go test -count=1 ./internal/templates ./public/test/viewtest/templates ./public/test/architecture/templates ./internal/builder/...
fi
