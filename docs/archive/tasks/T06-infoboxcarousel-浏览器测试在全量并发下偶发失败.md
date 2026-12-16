# T06 · infoboxcarousel 浏览器测试在全量并发下偶发失败

- **优先级**：P2　**工作量**：S（S ≤ 半天，M 1–3 天，L > 3 天）　**批次**：批0
- **前置依赖**：无
- **并行性**：可并行

## 背景与证据

全量 `go test ./...` 时 `pkg/builder/components/infoboxcarousel` 的 `TestInfoBoxCarouselArrowsAndDotsStillWork` 失败（耗时 13.8s）；
同一个包在干净检出上单独跑通过（7.7s）。说明是**对机器负载敏感的浏览器测试**，CI 里会随机变红。
还有一批同类浏览器测试（`*_browser_test.go`、`*.test.cjs` 的 puppeteer 用例），都可能有同样问题。

## 做什么

1. 复现：`go test ./pkg/builder/components/infoboxcarousel/ -count=5`，再在并发压力下复现（`stress` 或同时跑 `go test -p 8 ./pkg/builder/...`）。
2. 读测试里的等待方式：是否有固定 `sleep` / 过短的超时 / 依赖动画帧。参考提交 `1252759db`（"夹具不再把『网络空闲』当稳定性判据"）的做法，改成等待明确的 DOM 状态。
3. 修完后，对 `pkg/builder/components/*` 里其它 `*_browser_test.go`、`public/test/builder/unit/*browser*` 做同样的审阅，列出风险点写进提交说明。

## 涉及文件

- `pkg/builder/components/infoboxcarousel/*_test.go`

## 验收（全部满足才算完成）

- `go test ./pkg/builder/components/infoboxcarousel/ -count=10` 全部通过。
- 并发压力下（`go test -p 8 ./pkg/builder/...`）连续 3 次不再出现该用例失败。

---
通用要求见 [README.md](README.md)。
