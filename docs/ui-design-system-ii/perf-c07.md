# C07 五样本冷/暖缓存性能复测报告

- 测量日期：`2026-12-25`
- 对比版本：一期基线（`scratch/perf-after/raw.json`） → 二期 `HEAD` `1e72f3f46`（`scratch/perf-phase2-rerun/raw.json`）
- 浏览器与方法：`Chrome/158.0.8127.88`，同机、同构建模式、同夹具（`scripts/browser-perf/fixture.go.tmpl` 通过 `go test -overlay` 注入 `scratch/fixture-fixed.go.tmpl`，与一期完全一致），每种冷/暖场景 5 样本，取中位数（median）并记录最慢值（max）与 5 个原始值。
- 未采集指标声明：该驱动仅记录 `requests`、`gzipBytes`、`readyMs`、`longTasks`、`longMs`、`resources`，**未采集 CLS**（如实标注为未知）。

## 1. 负载抖动查因与复测说明

- **首轮采样（`scratch/perf-phase2/raw.json`）**：采样结束时 `uptime` 显示 1 分钟平均负载 `14.01`，所有场景（含零 JS 静态页 `plain`/`gallery`）后半程 `readyMs` 整体翻倍（如 `list-cold` 中位数 `262.0 ms`、`canvas-cold` `699.0 ms`、`gallery-cold` `86.1 ms`）。
- **复测采样（`scratch/perf-phase2-rerun/raw.json`）**：待负载回落（启动 `7.45` → 结束 `4.64`）后重跑同命令 5 样本，全 12 组场景 `longTasks` 中位数均为 `0`，`readyMs` 恢复正常基线范围。

## 2. 复测结果对比（5 样本中位数 / 最慢值 / 原始值）

| 场景 | 请求数（p1→p2） | gzip 字节（p1→p2） | `readyMs` p1 | `readyMs` 首轮(load 14) | `readyMs` 复测中位数 | `readyMs` 复测最慢 | `longTasks` (p1/复测) | 复测 5 样本 `readyMs` 原始值 |
|---|---:|---:|---:|---:|---:|---:|---:|---|
| `list-cold` | 5 → 5 | 137,891 → 138,449 (`+558 B`) | 135.6 | 262.0 | **105.2** | 173.5 | 0 / 0 | `[173.5, 102.2, 101.6, 105.2, 106.8]` |
| `list-warm` | 1 → 1 | 6,404 → 6,424 (`+20 B`) | 101.7 | 191.7 | **101.1** | 103.0 | 0 / 0 | `[99.4, 100.1, 103, 101.5, 101.1]` |
| `drawer-cold` | 1 → 1 | 1,462 → 1,462 (`+0 B`) | 59.6 | 117.7 | **54.8** | 86.4 | 0 / 0 | `[86.4, 54.6, 54.6, 54.8, 57]` |
| `drawer-warm` | 1 → 1 | 1,462 → 1,462 (`+0 B`) | 57.1 | 71.0 | **39.9** | 56.6 | 0 / 0 | `[53.6, 37.2, 56.6, 39.1, 39.9]` |
| `canvas-cold` | 32 → 32 | 721,727 → 722,283 (`+556 B`) | 335.7 | 699.0 | **309.1** | 323.3 | 0 / 0 | `[320.3, 288.2, 303.7, 309.1, 323.3]` |
| `canvas-warm` | 8 → 8 | 135,209 → 135,210 (`+1 B`) | 283.3 | 560.6 | **249.5** | 267.3 | 0 / 0 | `[230.7, 233.7, 249.5, 250.1, 267.3]` |
| `edit-cold` | 3 → 3 | 20,433 → 20,434 (`+1 B`) | 389.8 | 526.4 | **384.9** | 386.0 | 0 / 0 | `[376, 384.9, 368.9, 385, 386]` |
| `edit-warm` | 3 → 3 | 20,433 → 20,434 (`+1 B`) | 386.2 | 499.9 | **385.8** | 401.6 | 0 / 0 | `[385.8, 385.4, 368.6, 401.6, 387.2]` |
| `plain-cold`（无交互访客页） | 1 → 1 | 1,411 → 1,411 (`+0 B`) | 41.9 | 45.7 | **36.7** | 47.2 | 0 / 0 | `[31.9, 35.9, 36.7, 45.2, 47.2]` |
| `plain-warm` | 1 → 1 | 1,411 → 1,411 (`+0 B`) | 36.6 | 52.5 | **37.6** | 44.3 | 0 / 0 | `[44.3, 34.5, 37.8, 36.3, 37.6]` |
| `gallery-cold` | 3 → 3 | 6,345 → 6,347 (`+2 B`) | 51.7 | 86.1 | **59.9** | 64.2 | 0 / 0 | `[62.5, 45.5, 49.8, 64.2, 59.9]` |
| `gallery-warm` | 2 → 2 | 1,401 → 1,403 (`+2 B`) | 53.1 | 84.4 | **52.6** | 52.9 | 0 / 0 | `[35.8, 36.2, 52.7, 52.6, 52.9]` |

> 结论：不宣称“性能提升”；二期改动无未解释回退，请求数不变，全场景 `longTasks` 中位数为 `0`，无交互访客页（`plain`）保持 `1` 请求 / `1,411 B`（`+0 B`）、零脚本、零后台资产。

## 3. 传输 gzip 字节增量来源（逐资源）

- `list-cold`（`+558 B`）：
  - `/static/js/ui/admin-ui.bundle.min.js`：`83,570 → 84,094 B`（`+524 B`，A0 `request.ts`/`native-form.ts` 宿主状态路由与 `errorBox === target` 修复）
  - `/static/css/ui.min.css`：`17,077 → 17,091 B`（`+14 B`）
  - `/admin/inventory/warehouses`：`6,404 → 6,424 B`（`+20 B`，`resource.html` 属性渲染）
- `canvas-cold`（`+556 B`）：
  - 上述共享 `ui.min.css` 与 `admin-ui.bundle.min.js`
  - `/static/js/editor-app/bundle.min.js`：`163,267 → 163,284 B`（`+17 B`，E03 `navPanel` `clone(items)`）
  - `/workbench/preview`：`18,067 → 18,068 B`（`+1 B`）
- `edit-cold`：`/workbench/preview` `18,082 → 18,083 B`（`+1 B`）
- `plain`、`drawer`：传输字节完全不变（`+0 B`）。

## 4. 复现路径

- 样本文件：
  - 一期基线：`/home/sky/.gemini/antigravity/brain/80bd1a90-edd9-4e21-b97f-772cf3729f88/scratch/perf-after/raw.json`
  - 二期首轮：`/home/sky/.gemini/antigravity/brain/80bd1a90-edd9-4e21-b97f-772cf3729f88/scratch/perf-phase2/raw.json`
  - 二期复测：`/home/sky/.gemini/antigravity/brain/80bd1a90-edd9-4e21-b97f-772cf3729f88/scratch/perf-phase2-rerun/raw.json`
- 门禁：`go run ./cmd/assetbuild -check` / `bash scripts/check-assets-fresh.sh` 已通过（365 个产物无漂移）。
