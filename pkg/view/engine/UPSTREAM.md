# 上游基线

本目录内化自 `github.com/CloudyKit/jet/v6@v6.3.3`（Apache-2.0，见同目录 `LICENSE`）。

## 迁入范围

- 根包全部 `*.go` 与 `*_test.go`（包名由 `jet` 改为 `engine`）；
- `testData/` 上游夹具（上游测试按相对路径读取）；
- 子包 `jettest/`、`utils/`、`loaders/{embedfs,httpfs,multi}`（其测试依赖主包与夹具）。

未迁入：`docs/`、`examples/`、`profile.sh`、`stress.bash`、`appveyor.yml`、上游 `go.mod`/`go.sum`。
上游模块自身的 `go.mod` 只服务于该模块发布，本仓以根 `go.mod` 统一管理依赖。

## 内化约定

1. **行为等价优先**：迁入时除包名与 import 路径外不改任何语义；上游 `Runtime.Context()` 仍返回模板点上下文，请求级 Go `context.Context` 在 `T54-A2` 用独立命名补充。
2. **上游测试原样保留**：`go test ./pkg/view/engine/...` 必须全绿，任何上游用例修改都要在提交信息里说明理由。
3. **后续演化**（`T54-A2`/`A3`）在本目录内进行，并在提交信息中标注与上游基线的差异点；差异只在必要处出现，不做与基准无关的重写。
4. **依赖方向**：本目录只依赖标准库与 `github.com/CloudyKit/fastprinter`（上游 `eval.go` 使用），不依赖 `internal/**` 或 `pkg/view/jet`。
