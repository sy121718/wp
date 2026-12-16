# T32 · slider 组件测试耗时 105 秒

- **优先级**：P3　**工作量**：S（S ≤ 半天，M 1–3 天，L > 3 天）　**批次**：批4
- **前置依赖**：无
- **并行性**：可并行

## 背景与证据

`pkg/builder/components/slider` 单包测试 **105 秒**，是全量测试里最慢的包，拖慢本地与 CI 的反馈。

## 做什么

1. `go test -v -count=1 ./pkg/builder/components/slider/ 2>&1 | grep -E "^(=== RUN|--- )"` 找耗时最长的用例。
2. 多半是浏览器用例里的固定等待（见 T06）。把慢用例拆出来加 `testing.Short()` 跳过，或改成等明确状态。
3. 在 CI unit job 里对该包保持运行，但本地 `-short` 跳过。

## 涉及文件

- `pkg/builder/components/slider/*_test.go`

## 验收（全部满足才算完成）

- `go test ./pkg/builder/components/slider/ -short` ≤ 10 秒；完整运行结果不变。

---
通用要求见 [README.md](README.md)。
